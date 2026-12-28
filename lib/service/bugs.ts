import {
  bugKey, bugMoves, can, canEditBug, ForbiddenError, invalid, isFixed, normalizeTags, summarizeBugs, validBugStatus,
  ValidationError, validSeverity, canView,
  type Access, type Assignee, type Bug, type BugEvent, type BugFilter, type BugStatus, type BugSummary, type Execution,
  type Project, type Run, type Severity, type Step, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { accessFor, requirePermission, requireView, type App } from './app.ts';
import { deleteWithFiles } from './attachments.ts';
import { getExecution, getResultForCase } from './runs.ts';
import { notify } from './webhooks.ts';

// BugInput são os campos do formulário de bug.
export interface BugInput {
  title: string;
  description?: string;
  steps?: string;
  actual?: string;
  expected?: string;
  severity: string;
  status: string;
  environment?: string;
  externalLink?: string;
  foundVersion?: string;
  fixedVersion?: string;
  tags?: string;
  assigneeId?: number | null;
  // note explica a mudança de situação, no histórico.
  note?: string;
  // Ligações opcionais, informadas ao abrir o bug a partir de uma execução.
  caseId?: number | null;
  executionId?: number | null;
}

const trimmed = (value?: string): string => value?.trim() ?? '';

export function checkBug(input: BugInput): void {
  const errors = new ValidationError();
  if (!input.title.trim()) errors.add('title', 'err.required');
  if (!validSeverity(input.severity)) errors.add('severity', 'err.required');
  if (!validBugStatus(input.status)) errors.add('status', 'err.required');
  // Apenas http e https, para o link não virar um vetor de javascript: na tela.
  const link = trimmed(input.externalLink);
  if (link && !/^https?:\/\//i.test(link)) errors.add('external_link', 'err.link');
  errors.throwIfAny();
}

export function listBugs(app: App, actor: User, projectId: number, filter: BugFilter = {}): Bug[] {
  requireView(app, actor, projectId);
  return store.listBugs(app.db, projectId, filter);
}

// countBugs conta os bugs do filtro, para a paginação.
export function countBugs(app: App, actor: User, projectId: number, filter: BugFilter = {}): number {
  requireView(app, actor, projectId);
  return store.countBugs(app.db, projectId, filter);
}

// getBug devolve o bug validando o acesso ao projeto dele.
export function getBug(app: App, actor: User, bugId: number): { bug: Bug; access: Access } {
  const bug = store.getBug(app.db, bugId);
  return { bug, access: requireView(app, actor, bug.projectId) };
}

// createBug abre um bug no projeto. Quando vem de uma execução, as ligações com o
// caso e a execução são validadas.
export function createBug(app: App, actor: User, projectId: number, input: BugInput): Bug {
  const bug = saveNewBug(app, actor, projectId, input);
  announceBug(app, actor, bug);
  return bug;
}

export function saveNewBug(app: App, actor: User, projectId: number, input: BugInput): Bug {
  const access = requirePermission(app, actor, projectId, 'bugs.create');
  checkBug(input);
  // Quem só registra não decide a situação: o bug nasce aberto.
  if (input.status !== 'open' && !can(access, 'bugs.manage')) throw new ForbiddenError();
  const fields = { ...bugFields(app, projectId, input), reporterId: actor.id };
  return store.createBug(app.db, projectId, fields, changeBy(actor, input.note), app.now());
}

export function announceBug(app: App, actor: User, bug: Bug): void {
  const project = store.getProject(app.db, bug.projectId);
  notify(app, project.id, 'bug.created',
    (t) => t('notify.bug_created', bugKey(project.key, bug.seq), t(`severity.${bug.severity}`), bug.title, actor.name),
    `/projects/${project.id}/bugs/${bug.id}`, {
      bug_id: bug.id,
      seq: bug.seq,
      title: bug.title,
      severity: bug.severity,
      status: bug.status,
      reporter: actor.name,
    });
}

const changeBy = (actor: User, note?: string): store.BugChange => ({ userId: actor.id, note: trimmed(note), via: actor.via });

// updateBug altera o bug. As ligações com caso e execução não mudam: elas registram
// onde o defeito apareceu.
export function updateBug(app: App, actor: User, bugId: number, input: BugInput): Bug {
  const bug = store.getBug(app.db, bugId);
  checkBugUpdate(app, actor, bug, input);
  checkBug(input);
  return store.updateBug(app.db, bugId, bugFields(app, bug.projectId, input), changeBy(actor, input.note), app.now());
}

// checkBugUpdate deixa quem gerencia bugs mudar qualquer campo. Quem registrou o bug
// muda o que escreveu, e quem é responsável por ele muda a situação, com a versão da
// correção e a observação, só para onde bugMoves permite.
function checkBugUpdate(app: App, actor: User, bug: Bug, input: BugInput): void {
  const access = accessFor(app, actor, bug.projectId);
  if (can(access, 'bugs.manage')) return;
  const moved = input.status !== bug.status;
  if (moved && !bugMoves(access, bug, actor.id).includes(input.status as BugStatus)) throw new ForbiddenError();
  const { status, fixedVersion, note, ...content } = input;
  const current: BugInput = inputFromBug(bug);
  const changed = (Object.keys({ ...content, ...current }) as (keyof BugInput)[])
    .filter((field) => !['status', 'fixedVersion', 'note'].includes(field))
    .some((field) => (input[field] || '') !== (current[field] || ''));
  if ((changed || !moved) && !canEditBug(access, bug, actor.id)) throw new ForbiddenError();
}

// editableBug carrega o bug conferindo se a pessoa pode mudar os campos e as
// evidências dele.
export function editableBug(app: App, actor: User, bugId: number): Bug {
  const bug = store.getBug(app.db, bugId);
  if (!canEditBug(accessFor(app, actor, bug.projectId), bug, actor.id)) throw new ForbiddenError();
  return bug;
}

// changeBugStatus muda só a situação do bug, que é o dia a dia da correção e do
// reteste. A versão da correção só vale para bugs resolvidos.
export function changeBugStatus(app: App, actor: User, bugId: number, status: string, fixedVersion = '', note = ''): Bug {
  const input = inputFromBug(store.getBug(app.db, bugId));
  return updateBug(app, actor, bugId, { ...input, status, note, fixedVersion: fixedVersion.trim() || input.fixedVersion });
}

// inputFromBug copia o bug para os campos do formulário, para alterar só parte deles.
export const inputFromBug = (bug: Bug): Required<Omit<BugInput, 'note' | 'caseId' | 'executionId'>> => ({
  title: bug.title,
  description: bug.description,
  steps: bug.steps,
  actual: bug.actual,
  expected: bug.expected,
  severity: bug.severity,
  status: bug.status,
  environment: bug.environment,
  externalLink: bug.externalLink,
  foundVersion: bug.foundVersion,
  fixedVersion: bug.fixedVersion,
  tags: bug.tags.join(', '),
  assigneeId: bug.assigneeId,
});

// bugHistory devolve as mudanças de situação do bug.
export function bugHistory(app: App, actor: User, bugId: number): BugEvent[] {
  getBug(app, actor, bugId);
  return store.listBugEvents(app.db, bugId);
}

// BugFilterOptions são as tags e versões já usadas no projeto, e quantos bugs
// esperam reteste.
export interface BugFilterOptions {
  tags: string[];
  versions: string[];
  retest: number;
}

export function bugFilterOptions(app: App, actor: User, projectId: number): BugFilterOptions {
  requireView(app, actor, projectId);
  return {
    tags: store.listBugTags(app.db, projectId),
    versions: store.listVersions(app.db, projectId),
    retest: store.countBugsByStatus(app.db, projectId, 'resolved'),
  };
}

// listVersions lista as versões já usadas no projeto, para sugerir nos formulários:
// "3.2" e "v3.2" viram duas versões nos relatórios.
export function listVersions(app: App, actor: User, projectId: number): string[] {
  requireView(app, actor, projectId);
  return store.listVersions(app.db, projectId);
}

// deleteBug apaga o bug e também os arquivos anexados, para não deixar lixo no
// disco.
export function deleteBug(app: App, actor: User, bugId: number): void {
  const bug = store.getBug(app.db, bugId);
  requirePermission(app, actor, bug.projectId, 'project.manage');
  deleteWithFiles(app, bug.attachments, () => store.deleteBug(app.db, bugId));
}

// bugFields normaliza a entrada e valida as ligações opcionais.
export function bugFields(app: App, projectId: number, input: BugInput): store.BugFields {
  if (input.caseId && store.getTestCase(app.db, input.caseId).projectId !== projectId) throw new ForbiddenError();
  if (input.executionId) {
    const { runId } = store.getExecution(app.db, input.executionId);
    if (store.getRun(app.db, runId).projectId !== projectId) throw new ForbiddenError();
  }
  if (input.assigneeId && !canView(accessFor(app, store.getUser(app.db, input.assigneeId), projectId))) {
    throw invalid('assignee_id', 'err.not_project_member');
  }
  const status = input.status as BugStatus;
  return {
    title: input.title.trim(),
    description: trimmed(input.description),
    steps: trimmed(input.steps),
    actual: trimmed(input.actual),
    expected: trimmed(input.expected),
    severity: input.severity as Severity,
    status,
    environment: trimmed(input.environment),
    externalLink: trimmed(input.externalLink),
    foundVersion: trimmed(input.foundVersion),
    // Um bug ainda aberto não tem versão de correção, mesmo que já tenha tido.
    fixedVersion: isFixed(status) ? trimmed(input.fixedVersion) : '',
    tags: normalizeTags(input.tags ?? ''),
    caseId: input.caseId || null,
    executionId: input.executionId || null,
    reporterId: null,
    assigneeId: input.assigneeId || null,
  };
}

// bugAssignees lista quem pode ser responsável por um bug: todos que participam do
// projeto, seja qual for o perfil.
export function bugAssignees(app: App, actor: User, projectId: number): Assignee[] {
  requireView(app, actor, projectId);
  return store.listAssignees(app.db, projectId);
}

// bugDraftFromResult monta um bug pré-preenchido a partir de um caso que falhou, que
// é como o QA abre bugs na tela de execução.
export function bugDraftFromResult(app: App, actor: User, executionId: number, caseId: number): { input: BugInput; project: Project } {
  const { execution, run, access, result, version } = getResultForCase(app, actor, executionId, caseId);
  if (!can(access, 'bugs.create')) throw new ForbiddenError();
  return {
    project: store.getProject(app.db, run.projectId),
    input: {
      title: version.title,
      severity: 'medium',
      status: 'open',
      environment: run.environment,
      foundVersion: execution.build,
      tags: version.tags.join(', '),
      expected: expectedFromSteps(version.steps),
      steps: stepsToText(version.steps),
      actual: result.comment,
      caseId,
      executionId: execution.id,
    },
  };
}

// stepsToText transforma os passos do caso em um roteiro numerado, pronto para o
// desenvolvedor reproduzir.
const stepsToText = (steps: Step[]): string => steps.map((step, i) => `${i + 1}. ${step.action}`).join('\n');

// expectedFromSteps usa o resultado esperado do último passo como esperado do bug,
// que é o desfecho que falhou na maioria dos casos.
const expectedFromSteps = (steps: Step[]): string => steps.findLast((step) => step.expected)?.expected ?? '';

// BugReport reúne o que o relatório de bugs de uma execução mostra.
export interface BugReport {
  project: Project;
  run: Run;
  execution: Execution;
  bugs: Bug[];
  summary: BugSummary;
}

// bugReport monta o relatório de bugs de uma execução, que é o documento enviado ao
// time de desenvolvimento.
export function bugReport(app: App, actor: User, executionId: number): BugReport {
  const { execution, run } = getExecution(app, actor, executionId);
  const bugs = store.listBugsByExecution(app.db, executionId);
  return { project: store.getProject(app.db, run.projectId), run, execution, bugs, summary: summarizeBugs(bugs) };
}
