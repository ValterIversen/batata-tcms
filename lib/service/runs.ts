import {
  can, ForbiddenError, invalid, isOpen, passRate, validResultStatus,
  type Access, type Assignee, type CaseFilter, type CaseVersion, type Execution, type Permission, type Result, type Run,
  type RunCase, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { accessFor, requiredName, requirePermission, requireView, RuleError, type App } from './app.ts';
import { deleteWithFiles } from './attachments.ts';
import { caseOptions, pinnedCases, readyVersion, type CaseOptions } from './plans.ts';
import { notify } from './webhooks.ts';

// RunInput são os campos do formulário da run.
export interface RunInput {
  name: string;
  description?: string;
  environment?: string;
  build?: string;
  // assigneeIds são os responsáveis, entre quem pode executar no projeto.
  assigneeIds?: number[];
}

export function listRuns(app: App, actor: User, projectId: number, includeArchived = false): Run[] {
  requireView(app, actor, projectId);
  return store.listRuns(app.db, projectId, includeArchived);
}

// getRun devolve a run com seus casos e execuções.
export function getRun(app: App, actor: User, runId: number): { run: Run; cases: RunCase[]; executions: Execution[]; access: Access } {
  const run = store.getRun(app.db, runId);
  const access = requireView(app, actor, run.projectId);
  return { run, access, cases: store.listRunCases(app.db, runId), executions: store.listExecutions(app.db, runId) };
}

export function createRun(app: App, actor: User, projectId: number, input: RunInput): Run {
  requirePermission(app, actor, projectId, 'runs.execute');
  const { fields, assigneeIds } = cleanRun(app, projectId, input);
  return app.db.tx(() => {
    const { id } = store.createRun(app.db, projectId, fields, actor.id, app.now());
    store.setRunAssignees(app.db, id, assigneeIds);
    return store.getRun(app.db, id);
  });
}

export function updateRun(app: App, actor: User, runId: number, input: RunInput): Run {
  const { projectId } = editableRun(app, actor, runId);
  const { fields, assigneeIds } = cleanRun(app, projectId, input);
  return app.db.tx(() => {
    store.updateRun(app.db, runId, fields, app.now());
    store.setRunAssignees(app.db, runId, assigneeIds);
    return store.getRun(app.db, runId);
  });
}

function cleanRun(app: App, projectId: number, input: RunInput): { fields: store.RunFields; assigneeIds: number[] } {
  const fields = {
    name: requiredName(input.name),
    description: input.description?.trim() ?? '',
    environment: input.environment?.trim() ?? '',
    build: input.build?.trim() ?? '',
  };
  const assigneeIds = input.assigneeIds ?? [];
  assigneeIds.forEach((id) => checkAssignee(app, projectId, id));
  return { fields, assigneeIds };
}

function editableRun(app: App, actor: User, runId: number, permission: Permission = 'runs.execute'): Run {
  const run = store.getRun(app.db, runId);
  requirePermission(app, actor, run.projectId, permission);
  return run;
}

// caseAssignees lista quem pode executar casos no projeto.
export function caseAssignees(app: App, actor: User, projectId: number): Assignee[] {
  requireView(app, actor, projectId);
  return store.listAssignees(app.db, projectId, 'runs.execute');
}

// checkAssignee confere se a pessoa pode executar casos no projeto.
function checkAssignee(app: App, projectId: number, userId: number): void {
  if (!can(accessFor(app, store.getUser(app.db, userId), projectId), 'runs.execute')) {
    throw invalid('assignee_id', 'err.assignee_cannot_run');
  }
}

export function setRunArchived(app: App, actor: User, runId: number, archived: boolean): void {
  editableRun(app, actor, runId);
  store.setRunArchived(app.db, runId, archived ? app.now() : null, app.now());
}

// deleteRun apaga a run e, com ela, as execuções: exige arquivar antes e é de quem
// gerencia o projeto.
export function deleteRun(app: App, actor: User, runId: number): void {
  if (!editableRun(app, actor, runId, 'project.manage').archived) throw invalid('run', 'err.archive_first');
  deleteWithFiles(app, store.runAttachments(app.db, runId), () => store.deleteRun(app.db, runId));
}

// addCaseToRun inclui um caso fixando a versão pronta.
export function addCaseToRun(app: App, actor: User, runId: number, caseId: number, versionId?: number): void {
  const run = editableRun(app, actor, runId);
  store.addRunCases(app.db, runId, [readyVersion(app, run.projectId, caseId, versionId)]);
}

// addPlanToRun copia todos os casos de um plano, com as versões que o plano fixou.
export function addPlanToRun(app: App, actor: User, runId: number, planId: number): number {
  const run = editableRun(app, actor, runId);
  if (store.getTestPlan(app.db, planId).projectId !== run.projectId) throw new ForbiddenError();
  // Casos arquivados ficam de fora do ciclo novo.
  return store.addRunCases(app.db, runId, store.listPlanItems(app.db, planId).filter((item) => !item.archived));
}

// addCasesToRun inclui todos os casos prontos que combinam com o filtro (suíte e
// subsuítes, tag, prioridade, tipo ou texto) e devolve quantos entraram. Quem já
// está na run mantém a versão que tinha.
export function addCasesToRun(app: App, actor: User, runId: number, filter: CaseFilter): number {
  const run = editableRun(app, actor, runId);
  return store.addRunCases(app.db, runId, pinnedCases(app, run.projectId, { ...filter, excludeRunId: runId }));
}

export function removeCaseFromRun(app: App, actor: User, runId: number, caseId: number): void {
  editableRun(app, actor, runId);
  store.removeRunCase(app.db, runId, caseId);
}

// readyCasesForRun lista os casos prontos que ainda não estão na run.
export function readyCasesForRun(app: App, actor: User, runId: number): CaseOptions {
  const { projectId } = store.getRun(app.db, runId);
  requireView(app, actor, projectId);
  return caseOptions(app, projectId, { excludeRunId: runId });
}

// startExecution abre uma execução numerada com todos os casos da run. Sem versão
// informada, vale a da run.
export function startExecution(app: App, actor: User, runId: number, build = ''): Execution {
  const run = editableRun(app, actor, runId);
  if (run.caseCount === 0) throw new RuleError('run_empty');
  return store.createExecution(app.db, runId, build.trim() || run.build, actor.id, app.now());
}

// loadExecution carrega a execução e a run dela, já validando o acesso.
function loadExecution(app: App, actor: User, executionId: number): { execution: Execution; run: Run; access: Access } {
  const execution = store.getExecution(app.db, executionId);
  const run = store.getRun(app.db, execution.runId);
  return { execution, run, access: requireView(app, actor, run.projectId) };
}

// getExecution devolve a execução com seus resultados.
export const getExecution = (
  app: App, actor: User, executionId: number,
): { execution: Execution; run: Run; access: Access; results: Result[] } =>
  ({ ...loadExecution(app, actor, executionId), results: store.listResults(app.db, executionId) });

// getResultForCase devolve o resultado de um caso dentro da execução, com os passos
// da versão executada e os anexos.
export function getResultForCase(
  app: App, actor: User, executionId: number, caseId: number,
): { execution: Execution; run: Run; access: Access; result: Result; version: CaseVersion } {
  const loaded = loadExecution(app, actor, executionId);
  const result = store.getResultByCase(app.db, executionId, caseId);
  // A versão executada é a que ficou registrada no resultado.
  return { ...loaded, result, version: store.getCaseVersion(app.db, result.versionId) };
}

// RecordInput é a marcação de um caso na tela de execução.
export interface RecordInput {
  status: string;
  comment?: string;
  steps?: { position: number; status: string }[];
}

// recordResult grava o resultado de um caso. Execução encerrada não aceita
// alterações.
export function recordResult(app: App, actor: User, executionId: number, caseId: number, input: RecordInput): void {
  const { result } = editableResult(app, actor, executionId, caseId);
  const { status, comment = '', steps = [] } = input;
  if (!validResultStatus(status)) throw invalid('status', 'err.required');
  const checked = steps.map((step) => {
    if (!validResultStatus(step.status)) throw invalid('steps', 'err.required');
    return { position: step.position, status: step.status };
  });
  store.recordResult(app.db, result.id, {
    status, comment: comment.trim(), steps: checked, executedBy: actor.id, via: actor.via,
  }, app.now());
}

// assignResult define quem deve executar o caso. Sem ninguém, remove a atribuição.
export function assignResult(app: App, actor: User, executionId: number, caseId: number, assigneeId: number | null): void {
  const { run, result } = editableResult(app, actor, executionId, caseId);
  // Só quem pode executar no projeto recebe casos atribuídos.
  if (assigneeId) checkAssignee(app, run.projectId, assigneeId);
  store.assignResult(app.db, result.id, assigneeId || null, app.now());
}

// closeExecution encerra a execução, deixando os resultados somente leitura.
export function closeExecution(app: App, actor: User, executionId: number): void {
  const { execution, run } = loadExecution(app, actor, executionId);
  requirePermission(app, actor, run.projectId, 'runs.execute');
  if (!isOpen(execution)) throw new RuleError('execution_closed');
  store.closeExecution(app.db, executionId, app.now());

  // Avisa os sistemas externos com o resultado consolidado.
  const { total, passed, failed, blocked, skipped, ...progress } = store.executionProgress(app.db, executionId);
  const rate = passRate({ total, passed, failed, blocked, skipped, ...progress });
  notify(app, run.projectId, 'execution.closed',
    (t) => t('notify.execution_closed', run.name, execution.number, rate, passed, failed, blocked, skipped),
    `/projects/${run.projectId}/runs/${run.id}/executions/${executionId}/summary`, {
      execution_id: executionId,
      run: run.name,
      number: execution.number,
      environment: run.environment,
      build: execution.build,
      total,
      passed,
      failed,
      blocked,
      skipped,
      pass_rate: rate,
    });
}

// editableResult carrega o resultado garantindo permissão de edição e execução ainda
// aberta.
export function editableResult(app: App, actor: User, executionId: number, caseId: number): { execution: Execution; run: Run; result: Result } {
  const { execution, run } = loadExecution(app, actor, executionId);
  requirePermission(app, actor, run.projectId, 'runs.execute');
  if (!isOpen(execution)) throw new RuleError('execution_closed');
  return { execution, run, result: store.getResultByCase(app.db, executionId, caseId) };
}
