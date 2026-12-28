import {
  suitePaths, ValidationError,
  type CaseVersion, type TestCase, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { caseByKey } from './api.ts';
import { requirePermission, type App } from './app.ts';
import { checkCase, createCase, currentVersion, moveCase, newDraftFrom, updateCaseVersion, type CaseInput } from './cases.ts';
import { collectErrors, itemPrefix } from './errors.ts';

// maxSuiteDepth limita os níveis de uma suíte que vem de fora. Sem ele, um arquivo
// errado criaria milhares de suítes, uma dentro da outra.
export const maxSuiteDepth = 30;

// CaseDraft é um caso vindo de fora, da API ou de um arquivo, com suíte, tipo e
// contas pelo nome.
export interface CaseDraft extends Omit<CaseInput, 'typeId' | 'accountIds'> {
  // suite é o caminho, com o nome de cada nível. O que faltar é criado.
  suite: string[];
  type?: string;
  // accounts são os nomes das contas de teste.
  accounts?: string[];
}

// CaseDraftResult diz o que aconteceu com cada caso enviado, na mesma ordem.
export interface CaseDraftResult {
  case: TestCase;
  version: CaseVersion;
  // existing marca um caso que já estava na suíte com o mesmo título e por isso não
  // foi criado de novo.
  existing: boolean;
}

// key compara nomes sem diferenciar maiúsculas nem espaços nas pontas.
const key = (name: string): string => name.trim().toLowerCase();

// CaseLookup guarda o que a resolução dos nomes consulta, para uma lista longa não
// repetir as mesmas leituras.
export class CaseLookup {
  private app: App;
  private projectId: number;
  private types: Map<string, number>;
  private accounts: Map<string, number>;
  private suites = new Map<string, number>();
  private titles = new Map<number, Map<string, TestCase>>();

  constructor(app: App, projectId: number) {
    this.app = app;
    this.projectId = projectId;
    this.types = new Map(store.listCaseTypes(app.db, true).map((type) => [key(type.name), type.id]));
    this.accounts = new Map(store.listTestAccounts(app.db, projectId).map((account) => [key(account.name), account.id]));
    const suites = store.listSuites(app.db, projectId);
    const paths = suitePaths(suites);
    for (const suite of suites) if (!suite.archived) this.suites.set(key(paths.get(suite.id)!), suite.id);
  }

  // resolve troca os nomes pelos ids e confere o conteúdo, sem gravar nada.
  resolve(draft: CaseDraft): CaseInput {
    const { suite, type = '', accounts = [], ...content } = draft;
    const errors = new ValidationError();
    if (suite.length > maxSuiteDepth) errors.add('suite', 'err.suite_depth');
    const typeId = key(type) ? this.types.get(key(type)) : null;
    if (typeId === undefined) errors.add('type', 'err.not_found');
    const accountIds = accounts.map((name) => this.accounts.get(key(name)));
    if (accountIds.includes(undefined)) errors.add('accounts', 'err.not_found');
    const input = { ...content, priority: content.priority || 'medium', typeId, accountIds: accountIds as number[] };
    collectErrors(errors, '', () => checkCase(input));
    errors.throwIfAny();
    return input;
  }

  // suiteId acha a suíte do caminho, ou devolve undefined quando ela não existe.
  suiteId(path: string[]): number | undefined {
    return this.suites.get(key(path.join(' / ')));
  }

  // ensureSuite devolve a suíte do caminho, criando os níveis que faltarem.
  ensureSuite(path: string[]): number {
    let parent: number | null = null;
    path.forEach((name, i) => {
      const walked = path.slice(0, i + 1);
      const id = this.suiteId(walked) ?? store.createSuite(this.app.db, this.projectId, parent, name, this.app.now()).id;
      this.suites.set(key(walked.join(' / ')), id);
      parent = id;
    });
    return parent!;
  }

  // titlesIn lista os títulos ativos de uma suíte, em minúsculas.
  titlesIn(suiteId: number): Map<string, TestCase> {
    let titles = this.titles.get(suiteId);
    if (!titles) {
      const cases = store.listCases(this.app.db, this.projectId, { suiteId });
      titles = new Map(cases.map((item) => [key(item.version.title), item.case]));
      this.titles.set(suiteId, titles);
    }
    return titles;
  }
}

// createCases cria vários casos em rascunho. Tudo é conferido antes: se um caso
// tiver problema, nenhum entra. Repetir o envio não duplica, porque um título que
// já está na suíte é só devolvido.
export function createCases(app: App, actor: User, projectId: number, drafts: CaseDraft[]): CaseDraftResult[] {
  requirePermission(app, actor, projectId, 'cases.manage');
  const lookup = new CaseLookup(app, projectId);
  const problems = new ValidationError();
  const inputs = drafts.map((draft, i) => {
    const prefix = itemPrefix('cases', i, drafts.length);
    const input = collectErrors(problems, prefix, () => lookup.resolve(draft));
    if (draft.suite.length === 0) problems.add(`${prefix}suite`, 'err.required');
    return input;
  });
  problems.throwIfAny();

  return app.db.tx(() => drafts.map((draft, i) => {
    const suiteId = lookup.ensureSuite(draft.suite);
    const titles = lookup.titlesIn(suiteId);
    const existing = titles.get(key(draft.title));
    if (existing) return { case: existing, version: currentVersion(app, existing.id), existing: true };
    const created = createCase(app, actor, projectId, suiteId, inputs[i]!);
    titles.set(key(draft.title), created.case);
    return { ...created, existing: false };
  }));
}

// saveCaseDraft troca o conteúdo do caso, sempre em rascunho: se a última versão já
// estava pronta, ela fica como está e nasce uma nova para alguém aprovar.
export function saveCaseDraft(
  app: App, actor: User, projectKey: string, caseKey: string, draft: CaseDraft,
): { case: TestCase; version: CaseVersion } {
  const { project, case: testCase, version } = caseByKey(app, actor, projectKey, caseKey);
  requirePermission(app, actor, project.id, 'cases.manage');
  const lookup = new CaseLookup(app, project.id);
  const input = lookup.resolve(draft);

  return app.db.tx(() => {
    const target = version.status === 'draft' ? version : newDraftFrom(app, actor, testCase.id, version.id);
    const saved = updateCaseVersion(app, actor, testCase.id, target.id, input);
    // Sem suíte no corpo, o caso fica onde está.
    if (draft.suite.length === 0) return { case: testCase, version: saved };
    const suiteId = lookup.ensureSuite(draft.suite);
    if (suiteId !== testCase.suiteId) moveCase(app, actor, testCase.id, suiteId);
    return { case: { ...testCase, suiteId }, version: saved };
  });
}
