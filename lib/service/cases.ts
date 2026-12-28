import {
  cleanSteps, invalid, isEditable, normalizeTags, NotFoundError, ValidationError, validPriority,
  type CaseFilter, type CaseStatus, type CaseSummary, type CaseVersion, type Permission, type TestCase, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { checkProjectAccounts } from './accounts.ts';
import { requirePermission, requireView, RuleError, type App } from './app.ts';
import { checkActiveSuite } from './suites.ts';

// CaseInput é o conteúdo de uma versão vindo do formulário.
export interface CaseInput {
  title: string;
  description?: string;
  preconditions?: string;
  testData?: string;
  priority: string;
  typeId?: number | null;
  automated?: boolean;
  tags?: string;
  steps: { action: string; expected: string }[];
  // accountIds são as contas de teste usadas no caso.
  accountIds?: number[];
}

export function checkCase(input: CaseInput): void {
  const errors = new ValidationError();
  if (!input.title.trim()) errors.add('title', 'err.required');
  if (!validPriority(input.priority)) errors.add('priority', 'err.required');
  if (cleanSteps(input.steps).length === 0) errors.add('steps', 'err.steps_required');
  errors.throwIfAny();
}

const trimmed = (value?: string): string => value?.trim() ?? '';

// caseContent confere a entrada do formulário e a converte no conteúdo da versão.
function caseContent(app: App, projectId: number, input: CaseInput): store.VersionContent {
  checkCase(input);
  const accountIds = input.accountIds ?? [];
  checkProjectAccounts(app, projectId, accountIds);
  return {
    title: input.title.trim(),
    description: trimmed(input.description),
    preconditions: trimmed(input.preconditions),
    testData: trimmed(input.testData),
    priority: input.priority as CaseVersion['priority'],
    typeId: input.typeId || null,
    automated: input.automated ?? false,
    steps: cleanSteps(input.steps),
    tags: normalizeTags(input.tags ?? ''),
    accountIds,
  };
}

// draftBy faz do conteúdo um rascunho novo em nome de quem age.
const draftBy = (actor: User, content: store.VersionContent): store.NewVersion =>
  ({ ...content, status: 'draft', createdBy: actor.id, via: actor.via });

const copyContent = (version: CaseVersion): store.VersionContent =>
  ({ ...version, accountIds: version.accounts.map((account) => account.id) });

// createCase cria o caso com a primeira versão em rascunho.
export function createCase(
  app: App, actor: User, projectId: number, suiteId: number, input: CaseInput,
): { case: TestCase; version: CaseVersion } {
  requirePermission(app, actor, projectId, 'cases.manage');
  checkActiveSuite(app, projectId, suiteId);
  const content = caseContent(app, projectId, input);
  return store.createTestCase(app.db, projectId, suiteId, draftBy(actor, content), app.now());
}

// updateCaseVersion altera uma versão em rascunho. Versões prontas são imutáveis: é
// preciso criar uma nova.
export function updateCaseVersion(app: App, actor: User, caseId: number, versionId: number, input: CaseInput): CaseVersion {
  const { version, testCase } = editableVersion(app, actor, caseId, versionId);
  if (!isEditable(version.status)) throw new RuleError('version_locked');
  return store.updateCaseVersion(app.db, versionId, caseContent(app, testCase.projectId, input), app.now());
}

// markVersionReady congela a versão e aposenta a anterior que estava pronta, de
// modo que exista no máximo uma versão pronta corrente.
export function markVersionReady(app: App, actor: User, caseId: number, versionId: number): void {
  const { version } = editableVersion(app, actor, caseId, versionId);
  if (version.status !== 'draft') throw new RuleError('version_locked');
  app.db.tx(() => {
    // A versão pronta anterior vira obsoleta, mas continua valendo nos planos e
    // execuções que já a usavam.
    const previous = store.latestCaseVersion(app.db, caseId, 'ready');
    if (previous) store.setCaseVersionStatus(app.db, previous.id, 'obsolete', app.now());
    store.setCaseVersionStatus(app.db, versionId, 'ready', app.now());
  });
}

// confirmCaseDocs registra que a versão do caso continua certa depois das mudanças
// no sistema registradas na documentação, e o aviso some.
export function confirmCaseDocs(app: App, actor: User, caseId: number, versionId: number): void {
  editableVersion(app, actor, caseId, versionId);
  store.checkCaseVersionDocs(app.db, versionId, app.now());
}

// newDraftFrom copia uma versão pronta para um novo rascunho editável. Se já existir
// um rascunho aberto, ele é devolvido em vez de criar outro.
export function newDraftFrom(app: App, actor: User, caseId: number, versionId: number): CaseVersion {
  const { version } = editableVersion(app, actor, caseId, versionId);
  return store.latestCaseVersion(app.db, caseId, 'draft')
    ?? store.createCaseVersion(app.db, caseId, draftBy(actor, copyContent(version)), app.now());
}

// listCases aplica os filtros da tela de casos de teste.
export function listCases(app: App, actor: User, projectId: number, filter: CaseFilter = {}): CaseSummary[] {
  requireView(app, actor, projectId);
  return store.listCases(app.db, projectId, filter);
}

// countCases conta os casos do filtro, para a paginação.
export function countCases(app: App, actor: User, projectId: number, filter: CaseFilter = {}): number {
  requireView(app, actor, projectId);
  return store.countCases(app.db, projectId, filter);
}

// getCase devolve o caso, a versão pedida (ou a mais recente) e o histórico.
export function getCase(
  app: App, actor: User, caseId: number, versionId?: number,
): { case: TestCase; version: CaseVersion; history: CaseVersion[] } {
  const testCase = store.getTestCase(app.db, caseId);
  requireView(app, actor, testCase.projectId);
  const version = versionId ? versionOf(app, caseId, versionId) : currentVersion(app, caseId);
  return { case: testCase, version, history: store.listCaseVersions(app.db, caseId) };
}

// currentVersion é a versão mais recente do caso. Todo caso tem ao menos uma.
export function currentVersion(app: App, caseId: number, status?: CaseStatus): CaseVersion {
  const version = store.latestCaseVersion(app.db, caseId, status);
  if (!version) throw new NotFoundError();
  return version;
}

// versionOf carrega a versão conferindo se ela é do caso: impede ler ou alterar a
// de outro trocando o id na URL.
export function versionOf(app: App, caseId: number, versionId: number): CaseVersion {
  const version = store.getCaseVersion(app.db, versionId);
  if (version.caseId !== caseId) throw new NotFoundError();
  return version;
}

function editableVersion(app: App, actor: User, caseId: number, versionId: number): { version: CaseVersion; testCase: TestCase } {
  const version = versionOf(app, caseId, versionId);
  return { version, testCase: editableCase(app, actor, caseId) };
}

function editableCase(app: App, actor: User, caseId: number, permission: Permission = 'cases.manage'): TestCase {
  const testCase = store.getTestCase(app.db, caseId);
  requirePermission(app, actor, testCase.projectId, permission);
  return testCase;
}

// moveCase muda o caso de suíte.
export function moveCase(app: App, actor: User, caseId: number, suiteId: number): void {
  const { projectId } = editableCase(app, actor, caseId);
  checkActiveSuite(app, projectId, suiteId);
  store.moveTestCase(app.db, caseId, suiteId, store.nextCasePosition(app.db, suiteId), app.now());
}

// duplicateCase cria um caso novo, em rascunho, com o conteúdo de outro.
export function duplicateCase(app: App, actor: User, caseId: number): TestCase {
  const { projectId, suiteId } = editableCase(app, actor, caseId);
  checkActiveSuite(app, projectId, suiteId);
  const source = copyContent(currentVersion(app, caseId));
  const copy = draftBy(actor, { ...source, title: `${source.title} (cópia)` });
  return store.createTestCase(app.db, projectId, suiteId, copy, app.now()).case;
}

// setCaseArchived arquiva ou restaura o caso.
export function setCaseArchived(app: App, actor: User, caseId: number, archived: boolean): void {
  const { projectId, suiteId } = editableCase(app, actor, caseId);
  if (!archived) checkActiveSuite(app, projectId, suiteId);
  store.setTestCaseArchived(app.db, caseId, archived ? app.now() : null, app.now());
}

// deleteCase exige que o caso esteja arquivado e é de quem gerencia o projeto.
// Casos já executados não saem: apagá-los mudaria o resultado de execuções
// encerradas.
export function deleteCase(app: App, actor: User, caseId: number): void {
  const testCase = editableCase(app, actor, caseId, 'project.manage');
  if (!testCase.archived) throw invalid('case', 'err.archive_first');
  if (store.caseHasResults(app.db, caseId)) throw invalid('case', 'err.case_has_results');
  store.deleteTestCase(app.db, caseId);
}

// moveCases, archiveCases e markCasesReady aplicam a mesma ação a vários casos e
// devolvem quantos mudaram. Se um falhar, nenhum muda.
export const moveCases = (app: App, actor: User, caseIds: number[], suiteId: number): number =>
  app.db.tx(() => {
    for (const id of caseIds) moveCase(app, actor, id, suiteId);
    return caseIds.length;
  });

export const archiveCases = (app: App, actor: User, caseIds: number[]): number =>
  app.db.tx(() => {
    for (const id of caseIds) setCaseArchived(app, actor, id, true);
    return caseIds.length;
  });

// markCasesReady pula quem não tem rascunho: já está pronto.
export const markCasesReady = (app: App, actor: User, caseIds: number[]): number =>
  app.db.tx(() => {
    let done = 0;
    for (const id of caseIds) {
      const draft = store.latestCaseVersion(app.db, id, 'draft');
      if (!draft) continue;
      markVersionReady(app, actor, id, draft.id);
      done++;
    }
    return done;
  });
