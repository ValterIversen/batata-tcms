import {
  canView, NotFoundError, parseBugKey, parseCaseKey, suitePath, suitePaths, ValidationError, validResultStatus,
  type Attachment, type Bug, type CaseVersion, type Execution, type Project, type Run, type TestCase, type TestPlan, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { accessFor, requirePermission, RuleError, type App } from './app.ts';
import { attachToBug, type Upload } from './attachments.ts';
import { announceBug, bugFields, checkBug, saveNewBug, type BugInput } from './bugs.ts';
import { currentVersion } from './cases.ts';
import { collectErrors, itemPrefix, orNull } from './errors.ts';
import { addCasesToRun, addPlanToRun, closeExecution, createRun, recordResult, startExecution, type RunInput } from './runs.ts';

// Quem usa a API conhece os nomes e os identificadores visíveis, como APP-12, e não
// os ids. Aqui eles são trocados pelos registros.

// projectByKey resolve o projeto pelo prefixo, validando o acesso de quem chama.
export function projectByKey(app: App, actor: User, key: string): Project {
  const project = orNull(() => store.getProjectByKey(app.db, key.trim()));
  // Quem não participa do projeto não deve nem saber que ele existe.
  if (!project || !canView(accessFor(app, actor, project.id))) throw new RuleError('unknown_project');
  return project;
}

// SubmitResult é o resultado de um caso enviado pelo pipeline.
export interface SubmitResult {
  case: string;
  status: string;
  comment?: string;
  // steps é o resultado de cada passo, na ordem.
  steps?: string[];
}

// stepResults numera os resultados dos passos na ordem em que vieram.
export const stepResults = (statuses: string[] = []): { position: number; status: string }[] =>
  statuses.map((status, position) => ({ position, status }));

// SubmitResultsInput é o corpo aceito pelo endpoint de resultados.
export interface SubmitResultsInput {
  run: string;
  plan?: string;
  description?: string;
  environment?: string;
  build?: string;
  // newExecution força uma execução nova mesmo havendo uma aberta.
  newExecution?: boolean;
  // close encerra a execução ao final do envio.
  close?: boolean;
  results: SubmitResult[];
}

// SubmitResultsOutput conta o que foi aplicado, para o pipeline conseguir verificar o
// envio.
export interface SubmitResultsOutput {
  project: Project;
  run: Run;
  execution: Execution;
  applied: number;
  // ignored lista os casos que não existem no projeto ou não estão na run.
  ignored: string[];
}

// submitResults registra os resultados de uma rodada automatizada. A run é
// reaproveitada pelo nome. O plano, quando informado, define o conjunto de casos; sem
// ele, entram os próprios casos enviados — nos dois jeitos o pipeline manda sempre o
// mesmo corpo.
export function submitResults(app: App, actor: User, projectKey: string, input: SubmitResultsInput): SubmitResultsOutput {
  const project = projectByKey(app, actor, projectKey);
  requirePermission(app, actor, project.id, 'runs.execute');
  const errors = new ValidationError();
  if (!input.run.trim()) errors.add('run', 'err.required');
  const plan = findPlan(app, project.id, input.plan, errors);
  errors.throwIfAny();

  const { run, executionId, ignored } = app.db.tx(() => {
    const runId = findOrCreateRun(app, actor, project.id, { ...input, name: input.run });
    let submitted: store.PinnedCase[] = [];
    if (plan) {
      addPlanToRun(app, actor, runId, plan.id);
    } else {
      // Sem plano, o conjunto de casos é o que o pipeline enviar.
      const keys = input.results.filter((result) => validResultStatus(result.status)).map((result) => result.case);
      submitted = addCasesByKey(app, project, runId, keys).found;
    }
    // A contagem de casos mudou.
    const current = store.getRun(app.db, runId);
    const execution = findOrCreateExecution(app, actor, current, input.build, input.newExecution);
    // A execução reaproveitada pode ter sido aberta antes de um caso novo chegar.
    store.addMissingResults(app.db, execution.id, submitted, app.now());
    const refused = input.results.filter((result) => !applyResult(app, actor, project, execution.id, result));
    return { run: current, executionId: execution.id, ignored: refused.map((result) => result.case) };
  });

  if (input.close) closeExecution(app, actor, executionId);
  // Recarrega para devolver o progresso já atualizado.
  return {
    project, run, ignored,
    execution: store.getExecution(app.db, executionId),
    applied: input.results.length - ignored.length,
  };
}

// findPlan acha o plano pelo nome e anota o erro quando ele não existe.
function findPlan(app: App, projectId: number, name = '', errors: ValidationError): TestPlan | null {
  if (!name.trim()) return null;
  const plan = store.planByName(app.db, projectId, name.trim());
  if (!plan) errors.add('plan', 'err.not_found');
  return plan;
}

// addCasesByKey inclui na run os casos informados que ainda não estão nela e devolve
// todos com a versão que vale. Ficam de fora os que não existem, os arquivados e os
// que não têm versão pronta: eles voltam como ignorados.
function addCasesByKey(app: App, project: Project, runId: number, keys: string[]): { found: store.PinnedCase[]; ignored: string[] } {
  const inRun = new Map(store.listRunCases(app.db, runId).map((item) => [item.caseId, item.versionId]));
  const found: store.PinnedCase[] = [];
  const missing: store.PinnedCase[] = [];
  const ignored: string[] = [];
  for (const key of keys) {
    const testCase = findCase(app, project, key);
    const pinnedId = testCase && inRun.get(testCase.id);
    const versionId = pinnedId ?? (testCase && !testCase.archived && store.latestCaseVersion(app.db, testCase.id, 'ready')?.id);
    if (!testCase || !versionId) {
      ignored.push(key);
      continue;
    }
    const pinned = { caseId: testCase.id, versionId };
    found.push(pinned);
    if (!pinnedId) missing.push(pinned);
    inRun.set(testCase.id, versionId);
  }
  store.addRunCases(app.db, runId, missing);
  return { found, ignored };
}

// findCase encontra o caso pelo identificador visível, como APP-12.
function findCase(app: App, project: Project, key: string): TestCase | null {
  const seq = parseCaseKey(project.key, key);
  return seq === null ? null : orNull(() => store.caseBySeq(app.db, project.id, seq));
}

const findOrCreateRun = (app: App, actor: User, projectId: number, input: RunInput): number =>
  (store.runByName(app.db, projectId, input.name) ?? createRun(app, actor, projectId, {
    name: input.name, description: input.description, environment: input.environment, build: input.build,
  })).id;

// findOrCreateExecution reaproveita a execução aberta, a não ser que o pipeline peça
// uma nova ou esteja testando outra versão.
function findOrCreateExecution(app: App, actor: User, run: Run, build = '', forceNew = false): Execution {
  const open = forceNew ? null : store.openExecution(app.db, run.id);
  if (open && (!build.trim() || build.trim() === open.build)) return open;
  return startExecution(app, actor, run.id, build);
}

// applyResult grava um resultado. Devolve falso quando o caso não existe no projeto ou
// não faz parte da execução — o pipeline recebe essa lista de volta em vez de um erro,
// para não derrubar a rodada inteira por um caso.
function applyResult(app: App, actor: User, project: Project, executionId: number, result: SubmitResult): boolean {
  const testCase = findCase(app, project, result.case);
  if (!testCase || !validResultStatus(result.status)) return false;
  if (!orNull(() => store.getResultByCase(app.db, executionId, testCase.id))) return false;
  recordResult(app, actor, executionId, testCase.id, {
    status: result.status, comment: result.comment, steps: stepResults(result.steps),
  });
  return true;
}

// BugDraft é um bug vindo da API, com as ligações pelos nomes que quem está de fora
// conhece.
export interface BugDraft extends Omit<BugInput, 'severity' | 'status' | 'caseId' | 'assigneeId'> {
  severity?: string;
  status?: string;
  // case é o identificador visível, como APP-12.
  case?: string;
  // assignee é o nome ou o e-mail de alguém do projeto.
  assignee?: string;
}

// createBugs registra vários bugs de uma vez. O que der para deduzir do caso e da
// execução, como tags, versão e ambiente, não precisa vir no corpo.
export function createBugs(app: App, actor: User, projectKey: string, drafts: BugDraft[]): Bug[] {
  const project = projectByKey(app, actor, projectKey);
  requirePermission(app, actor, project.id, 'bugs.create');
  // Confere todos antes de gravar o primeiro: uma lista pela metade obrigaria quem
  // enviou a descobrir o que já entrou.
  const problems = new ValidationError();
  const inputs = drafts.map((draft, i) => collectErrors(problems, itemPrefix('bugs', i, drafts.length), () => {
    const input = resolveBug(app, project, draft);
    checkBug(input);
    bugFields(app, project.id, input);
    return input;
  }));
  problems.throwIfAny();

  // Relê para devolver também os nomes do caso e do responsável.
  const bugs = app.db.tx(() => inputs.map((input) => store.getBug(app.db, saveNewBug(app, actor, project.id, input!).id)));
  for (const bug of bugs) announceBug(app, actor, bug);
  return bugs;
}

// resolveBug troca os nomes por ids e completa o que o caso e a execução já dizem.
function resolveBug(app: App, project: Project, draft: BugDraft): BugInput {
  const { case: caseKey, assignee, ...fields } = draft;
  // Valores padrão deixam o corpo do pipeline mais curto.
  const input: BugInput = { ...fields, severity: draft.severity || 'medium', status: draft.status || 'open' };
  const errors = new ValidationError();
  input.assigneeId = collectErrors(errors, '', () => bugAssigneeByName(app, project.id, assignee ?? ''));

  if (input.executionId) {
    const execution = orNull(() => store.getExecution(app.db, input.executionId!));
    const run = execution && store.getRun(app.db, execution.runId);
    if (run?.projectId !== project.id) {
      errors.add('execution_id', 'err.not_found');
    } else {
      input.foundVersion ||= execution!.build;
      input.environment ||= run.environment;
    }
  }
  if (caseKey) {
    const testCase = findCase(app, project, caseKey);
    if (!testCase) {
      errors.add('case', 'err.not_found');
    } else {
      input.caseId = testCase.id;
      input.tags ||= currentVersion(app, testCase.id).tags.join(', ');
    }
  }
  errors.throwIfAny();
  return input;
}

// bugAssigneeByName encontra alguém do projeto pelo nome ou pelo e-mail. Nome vazio é
// bug sem responsável. Dois com o mesmo nome contam como não encontrado: é melhor
// pedir o e-mail do que errar a pessoa.
export function bugAssigneeByName(app: App, projectId: number, rawName: string): number | null {
  const name = rawName.trim().toLowerCase();
  if (!name) return null;
  const people = store.listAssignees(app.db, projectId);
  const matches = people.filter((person) => person.name.toLowerCase() === name);
  if (matches.length === 1) return matches[0].id;
  const account = store.getUserWithHash(app.db, name)?.user;
  if (!account || !people.some((person) => person.id === account.id)) {
    throw new ValidationError().add('assignee', 'err.not_found');
  }
  return account.id;
}

// bugByKey encontra o bug pelo identificador visível, como APP-B7.
export function bugByKey(app: App, actor: User, projectKey: string, key: string): { project: Project; bug: Bug } {
  const project = projectByKey(app, actor, projectKey);
  const seq = parseBugKey(project.key, key);
  if (seq === null) throw new NotFoundError();
  return { project, bug: store.bugBySeq(app.db, project.id, seq) };
}

// attachToBugByKey guarda um anexo a partir do identificador visível do bug, que é o
// que a API devolve ao criá-lo.
export const attachToBugByKey = async (app: App, actor: User, projectKey: string, key: string, file: Upload): Promise<Attachment> =>
  attachToBug(app, actor, bugByKey(app, actor, projectKey, key).bug.id, file);

// caseByKey encontra o caso pelo identificador visível, com a versão mais recente.
export function caseByKey(
  app: App, actor: User, projectKey: string, key: string,
): { project: Project; case: TestCase; version: CaseVersion } {
  const project = projectByKey(app, actor, projectKey);
  const testCase = findCase(app, project, key);
  if (!testCase) throw new NotFoundError();
  return { project, case: testCase, version: currentVersion(app, testCase.id) };
}

// OpenRunInput diz quais casos entram na run: um plano, uma lista, uma suíte ou uma
// tag, juntos ou separados.
export interface OpenRunInput {
  name: string;
  description?: string;
  environment?: string;
  build?: string;
  plan?: string;
  cases?: string[];
  suite?: string;
  tag?: string;
  newExecution?: boolean;
}

// openRun monta a run e abre a execução antes de haver qualquer resultado, que é como
// trabalha quem executa caso a caso e anexa evidências no caminho. Como no envio de
// resultados, a run é reaproveitada pelo nome.
export function openRun(app: App, actor: User, projectKey: string, input: OpenRunInput): SubmitResultsOutput {
  const project = projectByKey(app, actor, projectKey);
  requirePermission(app, actor, project.id, 'runs.execute');
  const errors = new ValidationError();
  if (!input.name.trim()) errors.add('name', 'err.required');
  const plan = findPlan(app, project.id, input.plan, errors);
  const tag = input.tag?.trim().toLowerCase() ?? '';
  const suiteId = input.suite?.trim() ? suiteByPath(app, project.id, input.suite) : undefined;
  if (suiteId === null) errors.add('suite', 'err.not_found');
  errors.throwIfAny();

  return app.db.tx(() => {
    const runId = findOrCreateRun(app, actor, project.id, input);
    if (plan) addPlanToRun(app, actor, runId, plan.id);
    if (suiteId || tag) addCasesToRun(app, actor, runId, { suiteId: suiteId ?? undefined, tag });
    const { ignored } = addCasesByKey(app, project, runId, input.cases ?? []);

    const run = store.getRun(app.db, runId);
    const execution = findOrCreateExecution(app, actor, run, input.build, input.newExecution);
    // Uma execução reaproveitada pode não ter os casos que entraram agora.
    store.addMissingResults(app.db, execution.id, store.listRunCases(app.db, runId), app.now());
    return { project, run, execution: store.getExecution(app.db, execution.id), applied: 0, ignored };
  });
}

// suiteByPath encontra uma suíte ativa pelo caminho escrito, como "Produto / Cupom".
function suiteByPath(app: App, projectId: number, path: string): number | null {
  const wanted = suitePath(path).join(' / ').toLowerCase();
  const suites = store.listSuites(app.db, projectId);
  const paths = suitePaths(suites);
  return suites.find((suite) => !suite.archived && paths.get(suite.id)!.toLowerCase() === wanted)?.id ?? null;
}
