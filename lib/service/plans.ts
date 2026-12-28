import {
  canEditPlan, ForbiddenError,
  type Access, type CaseFilter, type CaseSummary, type PlanItem, type TestPlan, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { accessFor, requiredName, requirePermission, requireView, RuleError, taken, type App } from './app.ts';
import { versionOf } from './cases.ts';

export function listTestPlans(app: App, actor: User, projectId: number, onlyActive = false): TestPlan[] {
  requireView(app, actor, projectId);
  return store.listTestPlans(app.db, projectId, onlyActive);
}

// getTestPlan devolve o plano com seus itens, validando o acesso ao projeto.
export function getTestPlan(app: App, actor: User, planId: number): { plan: TestPlan; items: PlanItem[]; access: Access } {
  const plan = store.getTestPlan(app.db, planId);
  const access = requireView(app, actor, plan.projectId);
  return { plan, access, items: store.listPlanItems(app.db, planId) };
}

// editablePlan carrega o plano conferindo se a pessoa pode mudá-lo: qualquer um, para
// quem gerencia planos, ou os próprios, para quem só os cria.
function editablePlan(app: App, actor: User, planId: number): TestPlan {
  const plan = store.getTestPlan(app.db, planId);
  if (!canEditPlan(accessFor(app, actor, plan.projectId), plan, actor.id)) throw new ForbiddenError();
  return plan;
}

const savePlan = (save: () => TestPlan): TestPlan => taken('name', 'err.plan_name_taken', save);

export function createTestPlan(app: App, actor: User, projectId: number, rawName: string, description = ''): TestPlan {
  requirePermission(app, actor, projectId, 'plans.create');
  const name = requiredName(rawName);
  return savePlan(() => store.createTestPlan(app.db, projectId, name, description.trim(), actor.id, app.now()));
}

// updateTestPlan altera nome, descrição e o estado de ativo.
export function updateTestPlan(app: App, actor: User, planId: number, rawName: string, description: string, active: boolean): TestPlan {
  editablePlan(app, actor, planId);
  const name = requiredName(rawName);
  return savePlan(() => store.updateTestPlan(app.db, planId, name, description.trim(), active, app.now()));
}

// deleteTestPlan apaga de vez. No dia a dia, basta inativar.
export function deleteTestPlan(app: App, actor: User, planId: number): void {
  requirePermission(app, actor, store.getTestPlan(app.db, planId).projectId, 'project.manage');
  store.deleteTestPlan(app.db, planId);
}

// addCaseToPlan inclui o caso fixando uma versão. Sem versão informada, usa a última
// pronta, o que também atualiza um item preso a uma versão antiga.
export function addCaseToPlan(app: App, actor: User, planId: number, caseId: number, versionId?: number): void {
  const plan = editablePlan(app, actor, planId);
  store.addPlanItems(app.db, planId, [readyVersion(app, plan.projectId, caseId, versionId)]);
}

// readyVersion resolve qual versão do caso usar: a informada ou a última pronta.
// Rascunhos não entram: planos e runs precisam apontar para conteúdo congelado.
export function readyVersion(app: App, projectId: number, caseId: number, versionId?: number): store.PinnedCase {
  if (store.getTestCase(app.db, caseId).projectId !== projectId) throw new ForbiddenError();
  const version = versionId ? versionOf(app, caseId, versionId) : store.latestCaseVersion(app.db, caseId, 'ready');
  if (!version || version.status === 'draft') throw new RuleError('case_not_ready');
  return { caseId, versionId: version.id };
}

export function removeCaseFromPlan(app: App, actor: User, planId: number, caseId: number): void {
  editablePlan(app, actor, planId);
  store.removePlanItem(app.db, planId, caseId);
}

// maxCaseOptions limita o campo de escolha de um caso. Acima disso a lista deixa de
// ajudar, e a tela orienta a usar o filtro.
const maxCaseOptions = 200;

// CaseOptions são os casos oferecidos para entrar em um plano ou em uma run.
export interface CaseOptions {
  cases: CaseSummary[];
  // total conta todos os disponíveis, inclusive os que passaram do limite.
  total: number;
}

export function caseOptions(app: App, projectId: number, only: CaseFilter): CaseOptions {
  const filter = { ...only, onlyReady: true, limit: maxCaseOptions };
  const cases = store.listCases(app.db, projectId, filter);
  // Só conta quando a lista encheu: do contrário, o total é ela mesma.
  return { cases, total: cases.length < maxCaseOptions ? cases.length : store.countCases(app.db, projectId, filter) };
}

// pinnedCases resolve um filtro nos casos prontos que ele alcança, entrando nas
// subsuítes.
export const pinnedCases = (app: App, projectId: number, filter: CaseFilter): store.PinnedCase[] =>
  store.listCases(app.db, projectId, { ...filter, onlyReady: true, includeSubSuites: true, includeArchived: false })
    .map((item) => ({ caseId: item.case.id, versionId: item.version.id }));

// addCasesToPlan inclui todos os casos prontos que combinam com o filtro e devolve
// quantos entraram.
export function addCasesToPlan(app: App, actor: User, planId: number, filter: CaseFilter): number {
  const plan = editablePlan(app, actor, planId);
  const pinned = pinnedCases(app, plan.projectId, { ...filter, excludePlanId: planId });
  store.addPlanItems(app.db, planId, pinned);
  return pinned.length;
}

// readyCasesForPlan lista os casos do projeto que já têm versão pronta e ainda não
// estão no plano.
export function readyCasesForPlan(app: App, actor: User, planId: number): CaseOptions {
  const { projectId } = store.getTestPlan(app.db, planId);
  requireView(app, actor, projectId);
  return caseOptions(app, projectId, { excludePlanId: planId });
}
