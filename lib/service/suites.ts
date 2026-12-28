import {
  activeSuites, buildSuiteTree, ForbiddenError, invalid, suiteDescendants,
  type Suite, type SuiteNode, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requiredName, requirePermission, requireView, type App } from './app.ts';

// suiteTree devolve a árvore de suítes do projeto com a contagem de casos.
export function suiteTree(app: App, actor: User, projectId: number, includeArchived = false): SuiteNode[] {
  requireView(app, actor, projectId);
  const suites = store.listSuites(app.db, projectId).filter((suite) => includeArchived || !suite.archived);
  return buildSuiteTree(suites, store.caseCountsBySuite(app.db, projectId, includeArchived));
}

// listSuitesFlat devolve as suítes ativas em lista, na ordem da árvore, para
// preencher campos de seleção.
export const listSuitesFlat = (app: App, actor: User, projectId: number): SuiteNode[] =>
  activeSuites(suiteTree(app, actor, projectId));

export function createSuite(app: App, actor: User, projectId: number, parentId: number | null, name: string): Suite {
  requirePermission(app, actor, projectId, 'cases.manage');
  name = requiredName(name);
  if (parentId) checkActiveSuite(app, projectId, parentId);
  return store.createSuite(app.db, projectId, parentId || null, name, app.now());
}

export function renameSuite(app: App, actor: User, suiteId: number, name: string): void {
  editableSuite(app, actor, suiteId);
  store.renameSuite(app.db, suiteId, requiredName(name), app.now());
}

// moveSuite muda a suíte de lugar na árvore, impedindo que ela vá parar dentro de
// si mesma.
export function moveSuite(app: App, actor: User, suiteId: number, parentId: number | null): void {
  const { projectId } = editableSuite(app, actor, suiteId);
  if (parentId) {
    checkActiveSuite(app, projectId, parentId);
    if (suiteDescendants(store.listSuites(app.db, projectId), suiteId).has(parentId)) {
      throw invalid('parent_id', 'err.suite_cycle');
    }
  }
  const position = store.nextSuitePosition(app.db, projectId, parentId || null);
  store.moveSuite(app.db, suiteId, parentId || null, position, app.now());
}

// setSuiteArchived arquiva ou restaura a suíte com tudo que está dentro dela.
export function setSuiteArchived(app: App, actor: User, suiteId: number, archived: boolean): void {
  const { parentId } = editableSuite(app, actor, suiteId);
  if (archived) return store.archiveSuite(app.db, suiteId, app.now());
  // Restaurar só a de dentro a deixaria escondida sob uma suíte arquivada.
  if (parentId && store.getSuite(app.db, parentId).archived) throw suiteArchived();
  store.restoreSuite(app.db, suiteId, app.now());
}

// deleteSuite só apaga pastas vazias, para não levar casos junto sem querer. Casos
// arquivados também contam: eles guardam o histórico das execuções.
export function deleteSuite(app: App, actor: User, suiteId: number): void {
  editableSuite(app, actor, suiteId);
  if (!store.suiteIsEmpty(app.db, suiteId)) throw invalid('suite', 'err.suite_not_empty');
  store.deleteSuite(app.db, suiteId);
}

function editableSuite(app: App, actor: User, suiteId: number): Suite {
  const suite = store.getSuite(app.db, suiteId);
  requirePermission(app, actor, suite.projectId, 'cases.manage');
  return suite;
}

// suiteArchived avisa que a suíte de destino precisa ser restaurada antes.
const suiteArchived = () => invalid('suite_id', 'err.suite_archived');

// checkActiveSuite confere a suíte que vai receber um caso ou outra suíte.
export function checkActiveSuite(app: App, projectId: number, suiteId: number): void {
  const suite = store.getSuite(app.db, suiteId);
  if (suite.projectId !== projectId) throw new ForbiddenError();
  if (suite.archived) throw suiteArchived();
}
