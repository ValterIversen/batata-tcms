import { clean, ruleChanges, type DocExport } from '../docs/index.ts';
import {
  buildDocTree, compare, docDescendants, docPathKey, docPaths, fold, invalid, isPublished, matchesChange, maxDocBody,
  maxSystemVersion, moduleTags, normalizeTags, NotFoundError, runeCount, searchDocs as searchPages, suitePath,
  ValidationError,
  type DocChange, type DocChangeFilter, type DocFilter, type DocMatch, type DocNode, type DocPage, type DocTagUsage,
  type DocVersion, type User,
} from '../domain/index.ts';
import * as store from '../store/index.ts';
import { requirePermission, requireView, type App } from './app.ts';
import { openAttachment, readAttachment } from './attachments.ts';
import { collectErrors, itemPrefix, orNull } from './errors.ts';

// DocMark registra que o sistema testado passou a funcionar de outro jeito, a partir
// de systemVersion, e não só que o texto mudou.
interface DocMark {
  // note diz o que mudou, para o histórico.
  note?: string;
  behavior?: boolean;
  systemVersion?: string;
}

// DocInput é o que a pessoa preenche ao escrever uma página.
export interface DocInput extends DocMark {
  parentId?: number | null;
  title: string;
  body: string;
  tags?: string;
  // base é a versão que estava na tela quando a edição começou.
  base?: number;
  // proposalId é a proposta que a pessoa ajustou antes de publicar.
  proposalId?: number | null;
}

function checkDoc(input: DocInput): void {
  const errors = new ValidationError();
  if (!input.title.trim()) errors.add('title', 'err.required');
  if (runeCount(input.body) > maxDocBody) errors.add('body', 'err.doc_too_long');
  checkMark(errors, input);
  errors.throwIfAny();
}

// checkMark confere a mudança no sistema: a linha do tempo só serve se disser o que
// mudou.
function checkMark(errors: ValidationError, { behavior, note = '', systemVersion = '' }: DocMark): void {
  if (behavior && !note.trim()) errors.add('note', 'err.doc_change_note');
  if (runeCount(systemVersion.trim()) > maxSystemVersion) errors.add('system_version', 'err.doc_system_version_long');
}

// docContent prepara o texto para ser guardado, em nome de quem age.
const docContent = (actor: User, title: string, body: string, tags: string, mark: DocMark): store.DocContent => ({
  title: title.trim(),
  body: clean(title.trim(), body),
  // Em ordem alfabética, para a comparação entre versões não acusar mudança só porque
  // a ordem é outra. A página é do módulo: a tag de uma regra é para os casos e bugs
  // que falam dela.
  tags: moduleTags(normalizeTags(tags)).sort(compare),
  note: mark.note?.trim() ?? '',
  behavior: mark.behavior ?? false,
  systemVersion: mark.systemVersion?.trim() ?? '',
  authorId: actor.id,
  via: actor.via,
});

// sameDoc diz se não há o que gravar: o texto é o publicado e ninguém marcou uma
// mudança no sistema. Quem esqueceu de marcar pode publicar o mesmo texto de novo,
// agora como mudança.
const sameDoc = (page: DocPage, content: store.DocContent): boolean =>
  isPublished(page) && !content.behavior && page.title === content.title && page.body === content.body
  && page.tags.join() === content.tags.join();

export function listDocs(app: App, actor: User, projectId: number, filter: DocFilter = {}): DocPage[] {
  requireView(app, actor, projectId);
  return store.listDocs(app.db, projectId, filter);
}

// docTree devolve a árvore de páginas do projeto, sem os textos.
export const docTree = (app: App, actor: User, projectId: number, archived = false): DocNode[] =>
  buildDocTree(listDocs(app, actor, projectId, { archived }));

const publishedDocs = (app: App, actor: User, projectId: number): DocPage[] =>
  listDocs(app, actor, projectId, { withBody: true }).filter(isPublished);

// searchDocs procura no título, no texto e nas tags das páginas publicadas.
export function searchDocs(app: App, actor: User, projectId: number, query: string, tag = ''): DocMatch[] {
  const pages = publishedDocs(app, actor, projectId).filter((page) => !tag || page.tags.includes(tag));
  return query.trim() ? searchPages(pages, query) : pages.map((page) => ({ page, snippet: '' }));
}

// getDoc devolve a página com o texto publicado. Fora do projeto da URL, ela não
// existe.
export function getDoc(app: App, actor: User, projectId: number, pageId: number): DocPage {
  requireView(app, actor, projectId);
  const page = store.getDoc(app.db, pageId);
  if (page.projectId !== projectId) throw new NotFoundError();
  return page;
}

// writableDoc carrega a página para uma alteração. Arquivada, ela só pode ser
// restaurada ou excluída.
function writableDoc(app: App, actor: User, projectId: number, pageId: number): DocPage {
  requirePermission(app, actor, projectId, 'docs.write');
  const page = getDoc(app, actor, projectId, pageId);
  if (page.archived) throw invalid('doc', 'err.doc_archived');
  return page;
}

// checkDocPlace confere se a página pode ficar dentro do pai pedido: ele existe, não
// está dentro dela e não tem outra com o mesmo título. Sem títulos repetidos, o
// caminho "Checkout / Cupom" é sempre uma página só.
function checkDocPlace(app: App, projectId: number, pageId: number, parentId: number | null, title: string): void {
  const pages = store.listDocs(app.db, projectId);
  if (parentId) {
    if (!pages.some((page) => page.id === parentId)) throw invalid('parent_id', 'err.not_found');
    if (pageId && docDescendants(pages, pageId).has(parentId)) throw invalid('parent_id', 'err.doc_cycle');
  }
  const taken = pages.some((page) => page.id !== pageId && page.parentId === parentId && fold(page.title) === fold(title.trim()));
  if (taken) throw invalid('title', 'err.doc_title_taken');
}

// createDoc publica uma página nova.
export function createDoc(app: App, actor: User, projectId: number, input: DocInput): number {
  requirePermission(app, actor, projectId, 'docs.write');
  checkDoc(input);
  const parentId = input.parentId || null;
  checkDocPlace(app, projectId, 0, parentId, input.title);
  const content = docContent(actor, input.title, input.body, input.tags ?? '', input);
  return store.createDoc(app.db, projectId, parentId, content, app.now());
}

// updateDoc publica uma nova versão do texto. Sem mudança, nada é gravado.
export function updateDoc(app: App, actor: User, projectId: number, pageId: number, input: DocInput): void {
  const page = writableDoc(app, actor, projectId, pageId);
  checkDoc(input);
  if (input.proposalId) currentProposal(app, page, input.proposalId);
  const parentId = input.parentId || null;
  checkDocPlace(app, projectId, pageId, parentId, input.title);
  // Duas pessoas editando a mesma página: quem salva depois precisa ver o que mudou,
  // em vez de apagar o trabalho da outra.
  if ((input.base ?? 0) !== page.version) throw invalid('base', 'err.doc_changed');

  app.db.tx(() => {
    if (page.parentId !== parentId) store.moveDoc(app.db, projectId, pageId, parentId);
    const content = docContent(actor, input.title, input.body, input.tags ?? '', input);
    if (sameDoc(page, content)) {
      if (input.proposalId) store.deleteDocProposal(app.db, pageId);
      return;
    }
    store.publishDoc(app.db, page, content, Boolean(input.proposalId), app.now());
    publishDocParents(app, parentId, content);
  });
}

// publishDocParents publica as páginas de cima que só existem para organizar esta e
// nunca tiveram texto. Quem aprovou a de dentro aprovou o lugar dela.
function publishDocParents(app: App, parentId: number | null, { authorId, via }: Pick<store.DocContent, 'authorId' | 'via'>): void {
  while (parentId) {
    const parent = store.getDoc(app.db, parentId);
    if (isPublished(parent) || parent.pending) return;
    const empty = { title: parent.title, body: '', tags: [], note: '', behavior: false, systemVersion: '', authorId, via };
    store.publishDoc(app.db, parent, empty, false, app.now());
    parentId = parent.parentId;
  }
}

// moveDoc leva a página, com as de dentro, para outro lugar da árvore.
export function moveDoc(app: App, actor: User, projectId: number, pageId: number, parentId: number | null): void {
  const page = writableDoc(app, actor, projectId, pageId);
  checkDocPlace(app, projectId, pageId, parentId || null, page.title);
  store.moveDoc(app.db, projectId, pageId, parentId || null);
}

// shiftDoc sobe ou desce a página entre as vizinhas: a ordem é a de leitura.
export function shiftDoc(app: App, actor: User, projectId: number, pageId: number, down: boolean): void {
  const page = writableDoc(app, actor, projectId, pageId);
  const siblings = store.listDocs(app.db, projectId).filter((other) => other.parentId === page.parentId).map((other) => other.id);
  const from = siblings.indexOf(pageId);
  const to = down ? from + 1 : from - 1;
  if (from < 0 || to < 0 || to >= siblings.length) return;
  [siblings[from], siblings[to]] = [siblings[to], siblings[from]];
  store.orderDocs(app.db, page.parentId, siblings);
}

// reviewDoc registra que a pessoa conferiu a página e ela continua certa.
export function reviewDoc(app: App, actor: User, projectId: number, pageId: number): void {
  if (!isPublished(writableDoc(app, actor, projectId, pageId))) throw new NotFoundError();
  store.reviewDoc(app.db, pageId, actor.id, app.now());
}

// setDocArchived arquiva ou restaura a página com tudo que está dentro dela.
export function setDocArchived(app: App, actor: User, projectId: number, pageId: number, archived: boolean): void {
  requirePermission(app, actor, projectId, 'docs.write');
  const page = getDoc(app, actor, projectId, pageId);
  if (archived) return store.archiveDoc(app.db, pageId, app.now());
  if (!page.archived) return;
  // Restaurar só a de dentro a deixaria escondida sob uma arquivada.
  if (page.parentId && store.getDoc(app.db, page.parentId).archived) throw invalid('doc', 'err.doc_parent_archived');
  checkDocPlace(app, projectId, pageId, page.parentId, page.title);
  store.restoreDoc(app.db, pageId);
}

// deleteDoc apaga de vez uma página arquivada, com o histórico e as de dentro.
export function deleteDoc(app: App, actor: User, projectId: number, pageId: number): void {
  requirePermission(app, actor, projectId, 'project.manage');
  if (!getDoc(app, actor, projectId, pageId).archived) throw invalid('doc', 'err.archive_first');
  store.deleteDoc(app.db, pageId);
}

// docHistory lista as versões publicadas da página.
export const docHistory = (app: App, actor: User, projectId: number, pageId: number): { page: DocPage; versions: DocVersion[] } =>
  ({ page: getDoc(app, actor, projectId, pageId), versions: store.listDocVersions(app.db, pageId) });

// docChanges monta a linha do tempo do projeto: as mudanças no sistema registradas na
// documentação, da mais nova para a mais antiga, com as regras de negócio que cada
// uma alterou.
export function docChanges(app: App, actor: User, projectId: number, filter: DocChangeFilter = {}): DocChange[] {
  requireView(app, actor, projectId);
  return store.listDocChanges(app.db, projectId)
    .filter(({ version }) => matchesChange(filter, version))
    .map(({ version, previous }) => ({ version, rules: ruleChanges(previous, version.body) }));
}

// restoreDocVersion publica de novo um texto antigo, como uma versão a mais: o
// histórico nunca anda para trás.
export function restoreDocVersion(app: App, actor: User, projectId: number, pageId: number, number: number, note: string): void {
  const page = writableDoc(app, actor, projectId, pageId);
  const old = store.listDocVersions(app.db, pageId).find((version) => version.number === number);
  if (!old) throw new NotFoundError();
  updateDoc(app, actor, projectId, pageId, {
    parentId: page.parentId, title: old.title, body: old.body, tags: old.tags.join(','), note, base: page.version,
  });
}

// DocDraft é um texto vindo da API, com o lugar da página pelo caminho.
export interface DocDraft extends DocMark {
  // path é o caminho, como "Checkout / Cupom". O que faltar é criado.
  path: string;
  body: string;
  // tags ausente mantém as que a página já tem.
  tags?: string[] | null;
}

// DocDraftResult diz o que aconteceu com cada texto enviado, na mesma ordem.
export interface DocDraftResult {
  page: DocPage;
  path: string;
  // unchanged marca um texto igual ao publicado, que não virou proposta.
  unchanged: boolean;
}

// proposeDocs guarda textos à espera de aprovação: o que uma IA ou um pipeline
// escreve só vale depois que uma pessoa lê. Tudo é conferido antes; se um tiver
// problema, nenhum entra.
export function proposeDocs(app: App, actor: User, projectId: number, drafts: DocDraft[]): DocDraftResult[] {
  requirePermission(app, actor, projectId, 'docs.write');
  const pages = store.listDocs(app.db, projectId, { withBody: true });
  const paths = docPaths(pages);
  const known = new Map(pages.map((page) => [docPathKey(paths.get(page.id)!), page]));

  const problems = new ValidationError();
  drafts.forEach((draft, i) => {
    collectErrors(problems, itemPrefix('docs', i, drafts.length), () => checkDocDraft(app, actor, draft, known));
  });
  problems.throwIfAny();

  return app.db.tx(() => drafts.map((draft) => {
    const page = ensureDoc(app, projectId, known, draft.path);
    const content = docContent(actor, page.title, draft.body, (draft.tags ?? page.tags).join(','), draft);
    const unchanged = sameDoc(page, content);
    if (!unchanged) store.proposeDoc(app.db, page, content, app.now());
    return { page, path: suitePath(draft.path).join(' / '), unchanged };
  }));
}

function checkDocDraft(app: App, actor: User, draft: DocDraft, known: Map<string, DocPage>): void {
  const errors = new ValidationError();
  if (suitePath(draft.path).length === 0) errors.add('path', 'err.required');
  if (!draft.body.trim()) errors.add('body', 'err.required');
  if (runeCount(draft.body) > maxDocBody) errors.add('body', 'err.doc_too_long');
  checkMark(errors, draft);
  // Mandar de novo troca a própria proposta. A de outra pessoa precisa ser resolvida
  // antes, senão o texto dela sumiria sem ninguém ler.
  const page = known.get(docPathKey(draft.path));
  if (page?.pending && store.getDocProposal(app.db, page.id).authorId !== actor.id) errors.add('path', 'err.doc_pending');
  errors.throwIfAny();
}

// ensureDoc devolve a página do caminho. As que faltarem são criadas sem texto
// publicado.
function ensureDoc(app: App, projectId: number, known: Map<string, DocPage>, path: string): DocPage {
  const names = suitePath(path);
  let page: DocPage | undefined = known.get(docPathKey(path));
  if (page) return page;
  names.forEach((name, i) => {
    const key = docPathKey(names.slice(0, i + 1).join(' / '));
    const found = known.get(key)
      ?? store.getDoc(app.db, store.createDocDraft(app.db, projectId, page?.id ?? null, name, app.now()));
    known.set(key, found);
    page = found;
  });
  return page!;
}

// docProposal devolve a página e a proposta que espera aprovação.
export const docProposal = (app: App, actor: User, projectId: number, pageId: number): { page: DocPage; proposal: DocVersion } =>
  ({ page: getDoc(app, actor, projectId, pageId), proposal: store.getDocProposal(app.db, pageId) });

// docProposals lista o que espera aprovação no projeto.
export function docProposals(app: App, actor: User, projectId: number): DocVersion[] {
  requireView(app, actor, projectId);
  return store.listDocProposals(app.db, projectId);
}

// currentProposal confere se a proposta ainda é a que a pessoa leu: quem escreveu
// pode ter mandado outra enquanto isso.
function currentProposal(app: App, page: DocPage, proposalId: number): DocVersion {
  const proposal = orNull(() => store.getDocProposal(app.db, page.id));
  if (proposal?.id !== proposalId) throw invalid('proposal', 'err.doc_proposal_changed');
  return proposal;
}

// approveDoc publica a proposta como está.
export function approveDoc(app: App, actor: User, projectId: number, pageId: number, proposalId: number): void {
  const page = writableDoc(app, actor, projectId, pageId);
  const proposal = currentProposal(app, page, proposalId);
  app.db.tx(() => {
    store.approveDoc(app.db, page, proposal, actor.id, app.now());
    publishDocParents(app, page.parentId, proposal);
  });
}

// discardDoc joga a proposta fora. Uma página que só existia por causa dela sai
// junto, e o mesmo vale para as de cima.
export function discardDoc(app: App, actor: User, projectId: number, pageId: number, proposalId: number): void {
  const page = writableDoc(app, actor, projectId, pageId);
  currentProposal(app, page, proposalId);
  app.db.tx(() => {
    store.deleteDocProposal(app.db, pageId);
    for (let id: number | null = pageId; id;) {
      // Uma página arquivada dentro dela também conta: excluir a levaria junto.
      const pages: DocPage[] = [...store.listDocs(app.db, projectId), ...store.listDocs(app.db, projectId, { archived: true })];
      const current: DocPage | undefined = pages.find((other) => other.id === id);
      if (!current || isPublished(current) || current.pending || docDescendants(pages, id).size > 1) return;
      store.deleteDoc(app.db, id);
      id = current.parentId;
    }
  });
}

// docTagUsage diz quantos casos e bugs em aberto existem em cada tag da página.
export function docTagUsage(app: App, actor: User, projectId: number, tags: string[]): DocTagUsage[] {
  requireView(app, actor, projectId);
  return store.docTagUsage(app.db, projectId, tags);
}

// docExport prepara as páginas publicadas para baixar em arquivos .md.
export const docExport = (app: App, actor: User, projectId: number, indexTitle: string): DocExport => ({
  pages: publishedDocs(app, actor, projectId),
  baseUrl: app.baseUrl,
  indexTitle,
  open: (attachmentId) => {
    try {
      const { attachment, path } = openAttachment(app, actor, attachmentId);
      return { attachment, content: () => readAttachment(path) };
    } catch {
      // A página continua com o link, que a pessoa pode não ter acesso para abrir.
      return null;
    }
  },
});
