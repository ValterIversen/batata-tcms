import {
  buildDocTree, docDescendants, docPaths, flattenDocs,
  type Access, type DocChangeMark, type DocNode, type DocPage, type DocVersion, type Project, type RuleCoverage,
} from '../domain/index.ts';
import { getProject, listDocs } from '../service/index.ts';
import { longDate } from './format.ts';
import type { Page } from './page.ts';
import { docUrl, projectUrl, withQuery } from './urls.ts';

// maxOpenDocs é até quantas páginas a árvore abre inteira. Acima disso, só o caminho até a
// página atual.
const maxOpenDocs = 40;

// DocsFrame é a moldura das telas de documentação: o projeto e a árvore de páginas à
// esquerda.
export interface DocsFrame {
  project: Project;
  access: Access;
  pages: DocPage[];
  tree: DocNode[];
  // current é a página aberta, ou zero.
  current: number;
  // trail são as páginas de cima da atual, da raiz para baixo.
  trail: DocPage[];
  paths: Map<number, string>;
}

export function loadDocsFrame({ app, user, id }: Page, current = 0): DocsFrame {
  const { project, access } = getProject(app, user, id('projectId'));
  const pages = listDocs(app, user, project.id);
  const byId = new Map(pages.map((page) => [page.id, page]));
  const trail: DocPage[] = [];
  for (let page = byId.get(current); page?.parentId && trail.length < pages.length;) {
    page = byId.get(page.parentId);
    if (page) trail.unshift(page);
  }
  return { project, access, pages, tree: buildDocTree(pages), current, trail, paths: docPaths(pages) };
}

// startsOpen diz se as páginas de dentro aparecem ao abrir a tela.
export const startsOpen = ({ pages, current, trail }: DocsFrame, { page }: DocNode): boolean =>
  pages.length <= maxOpenDocs || page.id === current || trail.some(({ id }) => id === page.id);

// possibleParents são as páginas que podem receber a atual: todas, menos ela e as que estão
// dentro dela.
export function possibleParents({ tree, pages, current }: DocsFrame): DocNode[] {
  const inside = current ? docDescendants(pages, current) : new Set();
  return flattenDocs(tree).filter(({ page }) => !inside.has(page.id));
}

// tagsOf junta as tags de vários itens, para um filtro.
export const tagsOf = (items: { tags: string[] }[]): string[] => [...new Set(items.flatMap(({ tags }) => tags))].sort();

export const optionLabel = ({ depth }: { depth: number }, name: string): string => '— '.repeat(depth) + name;

// changeLabel é a versão do sistema da mudança, ou a data quando ninguém disse.
export const changeLabel = ({ systemVersion, at }: DocChangeMark): string => systemVersion || longDate(at);

// newDocUrl abre o editor dentro de uma página e com um modelo, os dois opcionais.
export const newDocUrl = (projectId: number, parent = 0, template = ''): string =>
  withQuery(projectUrl(projectId, 'docs/new'), { parent, template });

// historyUrl abre o histórico em uma versão.
export const historyUrl = (projectId: number, pageId: number, version: number): string =>
  withQuery(docUrl(projectId, pageId, 'history'), { version });

export const ruleHistoryUrl = (projectId: number, pageId: number, rule: string): string =>
  withQuery(docUrl(projectId, pageId, 'history'), { rule });

// ruleUrl leva à regra dentro da página. Só um link comum, que recarrega a página, a deixa
// marcada no texto.
export const ruleUrl = (projectId: number, rule: RuleCoverage): string => `${docUrl(projectId, rule.page.id)}#${rule.id}`;

// VersionText é o que se compara entre duas versões.
export type VersionText = Pick<DocVersion, 'number' | 'title' | 'body' | 'tags'>;
