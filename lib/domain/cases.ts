import { parseRuleTag, ruleTag } from './rules.ts';
import { treeDescendants, treePaths, type Branch } from './tree.ts';

// CaseStatus é o estado de uma versão do caso de teste. Só o rascunho pode ser
// editado; pronto congela a versão, que passa a valer para planos e runs; e
// obsoleto aposenta a versão, que deixa de entrar em runs novas.
export type CaseStatus = 'draft' | 'ready' | 'obsolete';

export const caseStatuses: CaseStatus[] = ['draft', 'ready', 'obsolete'];

export const validCaseStatus = (value: string): value is CaseStatus => (caseStatuses as string[]).includes(value);

// isEditable diz se a versão ainda aceita alterações.
export const isEditable = (status: CaseStatus): boolean => status === 'draft';

// Priority é a prioridade do caso de teste.
export type Priority = 'low' | 'medium' | 'high' | 'critical';

// priorities lista as prioridades na ordem em que aparecem na interface.
export const priorities: Priority[] = ['low', 'medium', 'high', 'critical'];

export const validPriority = (value: string): value is Priority => (priorities as string[]).includes(value);

// Suite é uma pasta da árvore de casos de teste.
export interface Suite {
  id: number;
  projectId: number;
  parentId: number | null;
  name: string;
  position: number;
  archived: boolean;
  createdAt: Date;
  updatedAt: Date;
}

// SuiteNode é a suíte já montada em árvore, com a contagem de casos.
export interface SuiteNode {
  suite: Suite;
  children: SuiteNode[];
  caseCount: number;
  depth: number;
}

// CaseType é o cadastro configurável de tipos (End-to-end, Carga, Smoke...).
export interface CaseType {
  id: number;
  name: string;
  active: boolean;
}

// TestCase guarda a identidade do caso; o conteúdo vive nas versões.
export interface TestCase {
  id: number;
  projectId: number;
  suiteId: number;
  seq: number;
  position: number;
  archived: boolean;
  archivedAt: Date | null;
  createdAt: Date;
  updatedAt: Date;
}

// Step é um passo do caso: o que fazer e o que deve acontecer.
export interface Step {
  position: number;
  action: string;
  expected: string;
}

// CaseVersion é o conteúdo do caso em um momento. Uma vez pronta, é imutável.
export interface CaseVersion {
  id: number;
  caseId: number;
  version: number;
  status: CaseStatus;
  title: string;
  description: string;
  preconditions: string;
  // testData são os registros usados nos passos, como um pedido ou um cupom.
  testData: string;
  priority: Priority;
  typeId: number | null;
  typeName: string;
  automated: boolean;
  createdBy: number | null;
  via: string;
  createdAt: Date;
  updatedAt: Date;
  // docsCheckedAt é quando alguém confirmou que a versão continua certa depois
  // de uma mudança no sistema registrada na documentação.
  docsCheckedAt: Date | null;
  steps: Step[];
  tags: string[];
  accounts: TestAccount[];
}

// lastReview é a última vez que alguém mexeu na versão ou confirmou que ela
// continua certa. Uma mudança no sistema depois disso pede uma conferida.
export const lastReview = (version: CaseVersion): Date =>
  version.docsCheckedAt && version.docsCheckedAt > version.updatedAt ? version.docsCheckedAt : version.updatedAt;

// TestAccount é um usuário do sistema testado, para quem executa o caso entrar
// com ele. A senha fica legível, então só devem entrar contas de teste.
export interface TestAccount {
  id: number;
  projectId: number;
  name: string;
  login: string;
  password: string;
  environment: string;
  notes: string;
  createdAt: Date;
  updatedAt: Date;
  // caseCount é quantos casos usam a conta.
  caseCount: number;
}

// CaseSummary junta o caso e a sua versão mais recente, que é o que as listas
// mostram.
export interface CaseSummary {
  case: TestCase;
  version: CaseVersion;
}

// CaseFilter são os filtros da listagem de casos.
export interface CaseFilter {
  suiteId?: number;
  status?: CaseStatus | '';
  priority?: Priority | '';
  typeId?: number;
  tag?: string;
  query?: string;
  includeArchived?: boolean;
  // includeSubSuites estende o filtro de suíte às pastas de dentro dela.
  includeSubSuites?: boolean;
  // onlyReady usa a última versão pronta de cada caso, em vez da mais recente,
  // e deixa de fora quem não tem nenhuma. É o recorte de planos e runs.
  onlyReady?: boolean;
  // excludeRunId e excludePlanId deixam de fora o que já está neles.
  excludeRunId?: number;
  excludePlanId?: number;
  // Sem limit, traz tudo.
  limit?: number;
  offset?: number;
}

// filtersByVersion diz se o filtro olha para a versão do caso (situação,
// prioridade, tipo, tag ou texto), e não só para onde o caso está.
export const filtersByVersion = (filter: CaseFilter): boolean =>
  Boolean(filter.onlyReady || filter.status || filter.priority || filter.typeId || filter.tag || filter.query?.trim());

// caseKey monta o identificador visível do caso, como APP-123.
export const caseKey = (projectKey: string, seq: number): string => `${projectKey}-${seq}`;

// normalizeTags limpa, deixa em minúsculas e remove repetições, preservando a
// ordem em que foram digitadas. A tag de uma regra traz junto a do módulo, para o
// caso aparecer também em quem filtra só pelo módulo.
export function normalizeTags(raw: string): string[] {
  const tags = new Set<string>();
  for (const part of raw.split(/[,\n]/)) {
    const tag = part.trim().toLowerCase();
    if (!tag) continue;
    const rule = parseRuleTag(tag);
    if (rule) {
      tags.add(rule.module);
      tags.add(ruleTag(rule.module, rule.ruleId));
    } else {
      tags.add(tag);
    }
  }
  return [...tags];
}

// suitePath separa o caminho escrito de uma suíte, como "Produto / Cupom", nos
// nomes de cada nível.
export const suitePath = (raw: string): string[] => raw.split('/').map((part) => part.trim()).filter(Boolean);

// suitePaths monta o caminho escrito de cada suíte, pelo id.
export const suitePaths = (suites: Suite[]): Map<number, string> => treePaths(suiteBranches(suites));

// cleanSteps descarta passos totalmente vazios e renumera os que sobraram.
export function cleanSteps(steps: { action: string; expected: string }[]): Step[] {
  return steps
    .map((step) => ({ action: step.action.trim(), expected: step.expected.trim() }))
    .filter((step) => step.action || step.expected)
    .map((step, position) => ({ position, ...step }));
}

// activeSuites devolve as suítes não arquivadas da árvore numa lista só, na
// ordem em que aparecem, para preencher campos de seleção.
export function activeSuites(nodes: SuiteNode[]): SuiteNode[] {
  const flat: SuiteNode[] = [];
  const walk = (level: SuiteNode[]) => {
    for (const node of level) {
      if (node.suite.archived) continue;
      flat.push(node);
      walk(node.children);
    }
  };
  walk(nodes);
  return flat;
}

// suiteAncestors devolve a suíte e as que estão acima dela na árvore: o
// caminho que precisa ficar aberto para ela aparecer.
export function suiteAncestors(nodes: SuiteNode[], id: number): Set<number> {
  const path = new Set<number>();
  const walk = (level: SuiteNode[]): boolean =>
    level.some((node) => {
      if (node.suite.id !== id && !walk(node.children)) return false;
      path.add(node.suite.id);
      return true;
    });
  if (id) walk(nodes);
  return path;
}

// buildSuiteTree monta a árvore a partir da lista plana vinda do banco.
export function buildSuiteTree(suites: Suite[], caseCounts: Map<number, number>): SuiteNode[] {
  const nodes = new Map<number, SuiteNode>(
    suites.map((suite) => [suite.id, { suite, children: [], caseCount: caseCounts.get(suite.id) ?? 0, depth: 0 }]),
  );
  const roots: SuiteNode[] = [];
  for (const node of nodes.values()) {
    const parent = node.suite.parentId === null ? undefined : nodes.get(node.suite.parentId);
    // Pai ausente (dado inconsistente): trata como raiz para não sumir com a
    // suíte da tela.
    (parent ? parent.children : roots).push(node);
  }
  const setDepth = (level: SuiteNode[], depth: number) => {
    for (const node of level) {
      node.depth = depth;
      setDepth(node.children, depth + 1);
    }
  };
  setDepth(roots, 0);
  return roots;
}

// suiteDescendants devolve os ids da suíte e de tudo abaixo dela, usado para
// impedir que uma pasta seja movida para dentro de si mesma.
export const suiteDescendants = (suites: Suite[], rootId: number): Set<number> =>
  treeDescendants(suiteBranches(suites), rootId);

const suiteBranches = (suites: Suite[]): Branch[] => suites;
