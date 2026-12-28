import { suitePath } from './cases.ts';
import { treeDescendants, treePaths, type Branch } from './tree.ts';

const day = 24 * 60 * 60 * 1000;

// docReviewAfter é quanto tempo uma página fica sem ninguém conferir antes de
// pedir revisão: documentação velha engana mais do que ajuda.
export const docReviewAfter = 180 * day;

// maxDocBody é o tamanho máximo do texto de uma página, em caracteres.
export const maxDocBody = 200_000;

// maxSystemVersion é o tamanho máximo da versão do sistema, em caracteres.
export const maxSystemVersion = 60;

// DocPage é uma página da documentação do projeto. As páginas ficam umas dentro
// das outras, como pastas, e o texto é Markdown.
export interface DocPage {
  id: number;
  projectId: number;
  parentId: number | null;
  title: string;
  body: string;
  // hasText diz se há texto publicado, mesmo quando ele não veio na consulta.
  hasText: boolean;
  tags: string[];
  position: number;
  // version é a versão publicada. Zero é uma página que ainda não teve o texto
  // aprovado, criada a partir de uma proposta.
  version: number;
  // pending diz se há uma proposta esperando aprovação.
  pending: boolean;
  // authorName e via são de quem escreveu a versão publicada.
  authorName: string;
  via: string;
  // reviewedAt é a última vez que alguém confirmou que o texto está certo.
  reviewedAt: Date | null;
  reviewedBy: string;
  // lastChange é a última versão que registrou uma mudança no sistema, ou null.
  lastChange: DocChangeMark | null;
  archived: boolean;
  createdAt: Date;
  updatedAt: Date;
}

// isPublished diz se a página já tem um texto aprovado.
export const isPublished = (page: Pick<DocPage, 'version'>): boolean => page.version > 0;

// isStale diz se faz tempo demais que ninguém confere o texto. Uma página vazia,
// que só organiza as de dentro, não tem o que conferir.
export const isStale = (page: Pick<DocPage, 'version' | 'hasText' | 'reviewedAt'>, now: Date): boolean =>
  isPublished(page) && page.hasText && now.getTime() - (page.reviewedAt?.getTime() ?? 0) > docReviewAfter;

// DocVersion é o texto de uma página em um momento, ou uma proposta à espera de
// aprovação.
export interface DocVersion {
  id: number;
  pageId: number;
  // number é zero na proposta.
  number: number;
  // base é a versão de que a proposta partiu.
  base: number;
  title: string;
  body: string;
  tags: string[];
  note: string;
  // behavior marca a versão que registra uma mudança no sistema testado, e não
  // só no texto. systemVersion é a versão do sistema em que ela passou a valer.
  behavior: boolean;
  systemVersion: string;
  authorId: number | null;
  authorName: string;
  via: string;
  approvedBy: string;
  createdAt: Date;
}

// DocChangeMark é onde uma mudança no sistema ficou registrada: a versão da
// página, a versão do sistema e quando.
export interface DocChangeMark {
  number: number;
  systemVersion: string;
  at: Date;
}

// changedAfter diz se a mudança é mais nova que o momento dado, como a última
// edição de um caso de teste: o caso pode ter ficado para trás.
export const changedAfter = (mark: DocChangeMark | null, at: Date | null): boolean =>
  mark !== null && at !== null && mark.at > at;

// DocChange é uma mudança no sistema na linha do tempo do projeto: a versão da
// página que a registrou e as regras de negócio que ela alterou.
export interface DocChange {
  version: DocVersion;
  rules: DocRuleChange[];
}

// DocChangeFilter são os filtros da linha do tempo. from e to limitam o período,
// os dois inclusive.
export interface DocChangeFilter {
  tag?: string;
  systemVersion?: string;
  from?: Date | null;
  to?: Date | null;
}

// matchesChange diz se a mudança passa nos filtros.
export const matchesChange = (filter: DocChangeFilter, version: DocVersion): boolean =>
  (!filter.tag || version.tags.includes(filter.tag)) &&
  (!filter.systemVersion || version.systemVersion === filter.systemVersion) &&
  (!filter.from || version.createdAt >= filter.from) &&
  (!filter.to || version.createdAt <= filter.to);

// DocRule é uma regra de negócio do texto, como "RN-03 O cupom vencido é
// recusado". id é a âncora dela na página, e number, o número para ordenar.
export interface DocRule {
  id: string;
  code: string;
  number: number;
  text: string;
}

// DocRuleKind é o que aconteceu com uma regra entre duas versões.
export type DocRuleKind = 'added' | 'changed' | 'removed';

// DocRuleChange é uma regra que entrou, mudou ou saiu, com o texto de antes e o
// de depois.
export interface DocRuleChange {
  id: string;
  code: string;
  kind: DocRuleKind;
  before: string;
  after: string;
}

// DocRuleStep é uma volta na história de uma regra: a versão da página em que ela
// mudou e como ficou.
export interface DocRuleStep {
  version: DocVersion;
  change: DocRuleChange;
}

// DocFilter são os filtros da listagem de páginas. withBody traz também os
// textos, que a árvore não usa.
export interface DocFilter {
  archived?: boolean;
  withBody?: boolean;
}

// DocNode é a página já montada em árvore.
export interface DocNode {
  page: DocPage;
  children: DocNode[];
  depth: number;
}

// buildDocTree monta a árvore a partir da lista plana vinda do banco.
export function buildDocTree(pages: DocPage[]): DocNode[] {
  const nodes = new Map<number, DocNode>(pages.map((page) => [page.id, { page, children: [], depth: 0 }]));
  const roots: DocNode[] = [];
  for (const node of nodes.values()) {
    const parent = node.page.parentId === null ? undefined : nodes.get(node.page.parentId);
    // Sem o pai na lista, aparece na raiz para não sumir da tela.
    (parent ? parent.children : roots).push(node);
  }
  const setDepth = (level: DocNode[], depth: number) => {
    for (const node of level) {
      node.depth = depth;
      setDepth(node.children, depth + 1);
    }
  };
  setDepth(roots, 0);
  return roots;
}

// flattenDocs devolve as páginas na ordem de leitura: cada uma seguida das que
// estão dentro dela.
export const flattenDocs = (nodes: DocNode[]): DocNode[] =>
  nodes.flatMap((node) => [node, ...flattenDocs(node.children)]);

const docBranches = (pages: DocPage[]): Branch[] =>
  pages.map((page) => ({ id: page.id, parentId: page.parentId, name: page.title }));

// docPaths monta o caminho escrito de cada página, como "Checkout / Cupom".
export const docPaths = (pages: DocPage[]): Map<number, string> => treePaths(docBranches(pages));

// docDescendants devolve a página e tudo que está dentro dela.
export const docDescendants = (pages: DocPage[], rootId: number): Set<number> =>
  treeDescendants(docBranches(pages), rootId);

// docPathKey normaliza um caminho para comparação: "checkout/Cupom" e
// "Checkout / cupom" são a mesma página.
export const docPathKey = (path: string): string => fold(suitePath(path).join(' / '));

// DocMatch é uma página encontrada na busca, com o trecho em que ela apareceu.
export interface DocMatch {
  page: DocPage;
  snippet: string;
}

// searchDocs procura as páginas que têm todas as palavras, sem ligar para acento
// nem maiúsculas. Quanto mais palavras no título, mais no alto a página aparece.
export function searchDocs(pages: DocPage[], query: string): DocMatch[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const matches: (DocMatch & { inTitle: number })[] = [];
  for (const page of pages) {
    const title = fold(page.title);
    const text = `${title}\n${fold(page.tags.join(' '))}\n${fold(page.body)}`;
    if (!words.every((word) => text.includes(word))) continue;
    matches.push({
      page,
      snippet: snippet(page.body, words),
      inTitle: words.filter((word) => title.includes(word)).length,
    });
  }
  return matches.sort((a, b) => b.inTitle - a.inTitle).map(({ page, snippet }) => ({ page, snippet }));
}

// snippetLength é o tamanho aproximado do trecho mostrado na busca.
const snippetLength = 160;

// plainMarkdown tira do trecho a formatação mais comum: de um link ou imagem
// fica só o texto.
const plainMarkdown = (body: string): string =>
  body
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\*\*|`|#|\||---/g, (mark) => (mark === '|' ? ' ' : ''));

// snippet recorta o texto em volta da primeira palavra encontrada, sem partir
// palavras. fold troca letra por letra, então a posição no texto sem acento vale
// para o original.
function snippet(body: string, words: string[]): string {
  const text = plainMarkdown(body).split(/\s+/).filter(Boolean).join(' ');
  const folded = fold(text);
  const found = words.map((word) => folded.indexOf(word)).find((at) => at >= 0) ?? 0;
  let start = Math.max(0, found - snippetLength / 4);
  while (start > 0 && text[start - 1] !== ' ') start--;
  let end = Math.min(text.length, start + snippetLength);
  while (end < text.length && text[end] !== ' ') end++;
  return (start > 0 ? '…' : '') + text.slice(start, end) + (end < text.length ? '…' : '');
}

// DocTagUsage é o que o projeto tem com uma tag da página: o tamanho da
// cobertura de testes e os defeitos em aberto do módulo.
export interface DocTagUsage {
  tag: string;
  cases: number;
  openBugs: number;
}

const accents: Record<string, string> = {};
for (const [plain, marked] of Object.entries({ a: 'áàâãä', e: 'éèêë', i: 'íìîï', o: 'óòôõö', u: 'úùûü', c: 'ç', n: 'ñ' })) {
  for (const letter of marked) accents[letter] = plain;
}

// fold prepara um texto para comparação: minúsculas e sem acento. Troca letra por
// letra, então as posições continuam valendo.
export function fold(value: string): string {
  let lower = value.toLowerCase();
  if (lower.length !== value.length) {
    lower = value.replace(/[^\x00-\x7f]/g, (char) => (char.toLowerCase().length === 1 ? char.toLowerCase() : char)).replace(/[A-Z]/g, (char) => char.toLowerCase());
  }
  return lower.replace(/[à-ü]/g, (char) => accents[char] ?? char);
}
