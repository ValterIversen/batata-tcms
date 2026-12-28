import { NotFoundError, type DocFilter, type DocPage, type DocTagUsage, type DocVersion } from '../domain/index.ts';
import { nullDate, toDate, type Db, type Param, type Row } from './db.ts';
import { splitTags, taggedCases } from './tags.ts';

// DocContent é o texto de uma página e quem o escreveu. behavior e systemVersion
// registram uma mudança no sistema testado.
export interface DocContent {
  title: string;
  body: string;
  tags: string[];
  note: string;
  behavior: boolean;
  systemVersion: string;
  authorId: number | null;
  via: string;
}

// docSelect traz a página com as tags, quem escreveu a versão publicada, quem
// revisou por último, a última mudança no sistema e se há uma proposta esperando.
const docSelect = (withBody: boolean): string => `
  SELECT p.id, p.project_id, p.parent_id, p.title, ${withBody ? 'p.body' : "'' AS body"}, p.body <> '' AS has_text,
    p.position, p.version, p.reviewed_at, COALESCE(r.name, '') AS reviewer, COALESCE(a.name, '') AS author,
    COALESCE(v.via, '') AS via, p.archived_at, p.created_at, p.updated_at,
    EXISTS (SELECT 1 FROM doc_versions WHERE page_id = p.id AND number IS NULL) AS pending,
    COALESCE((SELECT group_concat(tag, char(31)) FROM (
      SELECT tag FROM doc_tags WHERE page_id = p.id ORDER BY tag
    )), '') AS tags,
    c.number AS change_number, c.system_version AS change_version, c.created_at AS changed_at
  FROM doc_pages p
  LEFT JOIN doc_versions v ON v.page_id = p.id AND v.number = p.version
  LEFT JOIN doc_versions c ON c.id = (
    SELECT id FROM doc_versions WHERE page_id = p.id AND behavior = 1 AND number IS NOT NULL ORDER BY number DESC LIMIT 1
  )
  LEFT JOIN users a ON a.id = v.author_id
  LEFT JOIN users r ON r.id = p.reviewed_by`;

const docFromRow = (row: Row): DocPage => ({
  id: row.id,
  projectId: row.project_id,
  parentId: row.parent_id,
  title: row.title,
  body: row.body,
  hasText: row.has_text !== 0,
  tags: splitTags(row.tags),
  position: row.position,
  version: row.version,
  pending: row.pending !== 0,
  authorName: row.author,
  via: row.via,
  reviewedAt: nullDate(row.reviewed_at),
  reviewedBy: row.reviewer,
  lastChange:
    row.change_number === null
      ? null
      : { number: row.change_number, systemVersion: row.change_version, at: toDate(row.changed_at) },
  archived: row.archived_at !== null,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});

// listDocs devolve as páginas do projeto na ordem em que aparecem dentro de cada
// pai.
export const listDocs = (db: Db, projectId: number, filter: DocFilter = {}): DocPage[] =>
  db.all(`${docSelect(Boolean(filter.withBody))}
    WHERE p.project_id = ? AND p.archived_at IS ${filter.archived ? 'NOT NULL' : 'NULL'}
    ORDER BY p.position, p.title COLLATE NOCASE`, projectId).map(docFromRow);

// listDocsByTags devolve, sem os textos, as páginas publicadas que têm alguma das
// tags. É o que liga um caso ou um bug à documentação do módulo.
export function listDocsByTags(db: Db, projectId: number, tags: string[]): DocPage[] {
  if (tags.length === 0) return [];
  return db.all(`${docSelect(false)}
    WHERE p.project_id = ? AND p.archived_at IS NULL AND p.version > 0
      AND EXISTS (SELECT 1 FROM doc_tags WHERE page_id = p.id AND tag IN (${tags.map(() => '?').join(',')}))
    ORDER BY p.title COLLATE NOCASE`, projectId, ...tags).map(docFromRow);
}

export const getDoc = (db: Db, id: number): DocPage => docFromRow(db.one(`${docSelect(true)} WHERE p.id = ?`, id));

// createDoc cria a página já publicada, na versão 1, e devolve o id dela.
export function createDoc(db: Db, projectId: number, parentId: number | null, content: DocContent, now: Date): number {
  return db.tx(() => {
    const id = createDocDraft(db, projectId, parentId, content.title, now);
    publish(db, id, 1, content, now);
    return id;
  });
}

// createDocDraft cria a página sem texto publicado, para receber uma proposta.
export const createDocDraft = (db: Db, projectId: number, parentId: number | null, title: string, now: Date): number =>
  db.value(`
    INSERT INTO doc_pages (project_id, parent_id, title, position, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?)
    RETURNING id`, projectId, parentId, title, nextPosition(db, projectId, parentId), now, now);

const nextPosition = (db: Db, projectId: number, parentId: number | null): number =>
  db.value('SELECT COALESCE(MAX(position), -1) + 1 FROM doc_pages WHERE project_id = ? AND parent_id IS ?', projectId, parentId);

// publishDoc guarda o texto como a próxima versão. Se ele nasceu de uma proposta
// editada antes de aprovar, a proposta sai de cena junto.
export function publishDoc(db: Db, page: DocPage, content: DocContent, dropProposal: boolean, now: Date): void {
  db.tx(() => {
    if (dropProposal) deleteDocProposal(db, page.id);
    publish(db, page.id, page.version + 1, content, now);
  });
}

// publish grava a versão e a deixa no ar. Publicar conta como revisão.
function publish(db: Db, id: number, version: number, content: DocContent, now: Date): void {
  createVersion(db, id, version, version - 1, content, now);
  show(db, id, version, content, content.authorId, now);
}

function createVersion(db: Db, id: number, number: number | null, base: number, content: DocContent, now: Date): void {
  db.run(`
    INSERT INTO doc_versions (page_id, number, base, title, body, tags, note, behavior, system_version, author_id, via, created_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
  id, number, base, content.title, content.body, content.tags.join('\x1f'), content.note, content.behavior,
  // A versão do sistema só tem sentido em uma mudança no sistema.
  content.behavior ? content.systemVersion : '', content.authorId, content.via, now);
}

// show põe o texto na página.
function show(
  db: Db, id: number, version: number, content: Pick<DocContent, 'title' | 'body' | 'tags'>, reviewerId: number | null, now: Date,
): void {
  db.run(`
    UPDATE doc_pages SET title = ?, body = ?, version = ?, reviewed_at = ?, reviewed_by = ?, updated_at = ?
    WHERE id = ?`, content.title, content.body, version, now, reviewerId, now, id);
  db.run('DELETE FROM doc_tags WHERE page_id = ?', id);
  for (const tag of content.tags) db.run('INSERT INTO doc_tags (page_id, tag) VALUES (?, ?)', id, tag);
}

// proposeDoc guarda um texto à espera de aprovação, no lugar do que estivesse
// esperando.
export function proposeDoc(db: Db, page: DocPage, content: DocContent, now: Date): void {
  db.tx(() => {
    deleteDocProposal(db, page.id);
    createVersion(db, page.id, null, page.version, content, now);
  });
}

// approveDoc publica a proposta. A autoria continua de quem escreveu, e a página
// passa a constar como revisada por quem aprovou.
export function approveDoc(db: Db, page: DocPage, proposal: DocVersion, approverId: number, now: Date): void {
  db.tx(() => {
    const version = page.version + 1;
    db.run('UPDATE doc_versions SET number = ?, approved_by = ?, created_at = ? WHERE id = ?', version, approverId, now, proposal.id);
    show(db, page.id, version, proposal, approverId, now);
  });
}

export const deleteDocProposal = (db: Db, pageId: number): void =>
  db.run('DELETE FROM doc_versions WHERE page_id = ? AND number IS NULL', pageId);

const versionColumns = `
  v.id, v.page_id, COALESCE(v.number, 0) AS number, v.base, v.title, v.body, v.tags, v.note, v.behavior,
  v.system_version, v.author_id, COALESCE(a.name, '') AS author, v.via, COALESCE(p.name, '') AS approver, v.created_at`;

const versionPeople = `
  LEFT JOIN users a ON a.id = v.author_id
  LEFT JOIN users p ON p.id = v.approved_by`;

const listVersions = (db: Db, rest: string, ...params: Param[]): DocVersion[] =>
  db.all(`SELECT ${versionColumns} FROM doc_versions v ${versionPeople} ${rest}`, ...params).map(versionFromRow);

const versionFromRow = (row: Row): DocVersion => ({
  id: row.id,
  pageId: row.page_id,
  number: row.number,
  base: row.base,
  title: row.title,
  body: row.body,
  tags: splitTags(row.tags),
  note: row.note,
  behavior: row.behavior !== 0,
  systemVersion: row.system_version,
  authorId: row.author_id,
  authorName: row.author,
  via: row.via,
  approvedBy: row.approver,
  createdAt: toDate(row.created_at),
});

// listDocChanges devolve as mudanças no sistema registradas nas páginas do
// projeto que não estão arquivadas, da mais nova para a mais antiga, com o texto
// da versão anterior, para ver o que cada uma mudou.
export const listDocChanges = (db: Db, projectId: number): { version: DocVersion; previous: string }[] =>
  db.all(`
    SELECT ${versionColumns}, COALESCE(b.body, '') AS previous
    FROM doc_versions v
    JOIN doc_pages d ON d.id = v.page_id
    LEFT JOIN doc_versions b ON b.page_id = v.page_id AND b.number = v.number - 1
    ${versionPeople}
    WHERE d.project_id = ? AND d.archived_at IS NULL AND v.behavior = 1 AND v.number IS NOT NULL
    ORDER BY v.created_at DESC, v.id DESC`, projectId)
    .map((row) => ({ version: versionFromRow(row), previous: row.previous }));

// listDocVersions devolve as versões publicadas, da mais nova para a mais antiga.
export const listDocVersions = (db: Db, pageId: number): DocVersion[] =>
  listVersions(db, 'WHERE v.page_id = ? AND v.number IS NOT NULL ORDER BY v.number DESC', pageId);

// getDocProposal devolve a proposta que espera aprovação.
export function getDocProposal(db: Db, pageId: number): DocVersion {
  const [proposal] = listVersions(db, 'WHERE v.page_id = ? AND v.number IS NULL', pageId);
  if (!proposal) throw new NotFoundError();
  return proposal;
}

// listDocProposals devolve as propostas do projeto, da mais antiga para a mais
// nova: a ordem em que esperam.
export const listDocProposals = (db: Db, projectId: number): DocVersion[] =>
  listVersions(db, `
    JOIN doc_pages d ON d.id = v.page_id
    WHERE d.project_id = ? AND d.archived_at IS NULL AND v.number IS NULL
    ORDER BY v.created_at, v.id`, projectId);

// reviewDoc registra que alguém conferiu o texto e ele continua certo.
export const reviewDoc = (db: Db, id: number, userId: number, now: Date): void =>
  db.run('UPDATE doc_pages SET reviewed_at = ?, reviewed_by = ? WHERE id = ?', now, userId, id);

// moveDoc leva a página para dentro de outra, no fim da lista.
export const moveDoc = (db: Db, projectId: number, id: number, parentId: number | null): void =>
  db.tx(() => place(db, id, parentId, nextPosition(db, projectId, parentId)));

// orderDocs grava a ordem das páginas que estão dentro do mesmo pai.
export const orderDocs = (db: Db, parentId: number | null, ids: number[]): void =>
  db.tx(() => ids.forEach((id, position) => place(db, id, parentId, position)));

const place = (db: Db, id: number, parentId: number | null, position: number): void =>
  db.run('UPDATE doc_pages SET parent_id = ?, position = ? WHERE id = ?', parentId, position, id);

// docTree lista a página informada e todas as que estão dentro dela.
const docTree = `WITH RECURSIVE tree(id) AS (
  SELECT ?
  UNION
  SELECT p.id FROM doc_pages p JOIN tree t ON p.parent_id = t.id
)`;

// archiveDoc arquiva a página com as que estão dentro dela. O que já estava
// arquivado mantém o horário antigo, e por isso não volta em restoreDoc.
export const archiveDoc = (db: Db, id: number, now: Date): void =>
  db.run(`${docTree}
    UPDATE doc_pages SET archived_at = ?
    WHERE id IN (SELECT id FROM tree) AND archived_at IS NULL`, id, now);

// restoreDoc desfaz o archiveDoc: volta só o que foi arquivado junto.
export const restoreDoc = (db: Db, id: number): void =>
  db.run(`${docTree}
    UPDATE doc_pages SET archived_at = NULL
    WHERE id IN (SELECT id FROM tree) AND archived_at = (SELECT archived_at FROM doc_pages WHERE id = ?)`, id, id);

// deleteDoc exclui a página, o histórico e as páginas de dentro.
export const deleteDoc = (db: Db, id: number): void => db.run('DELETE FROM doc_pages WHERE id = ?', id);

// docTagUsage conta, para cada tag, os casos de teste e os bugs em aberto.
export const docTagUsage = (db: Db, projectId: number, tags: string[]): DocTagUsage[] =>
  tags.map((tag) => {
    const row = db.one(`
      SELECT
        (SELECT COUNT(*) ${taggedCases} AND c.archived_at IS NULL) AS cases,
        (SELECT COUNT(*) FROM bugs b JOIN bug_tags t ON t.bug_id = b.id
          WHERE b.project_id = g.project_id AND t.tag = g.name AND b.status IN ('open', 'in_progress')) AS open_bugs
      FROM (SELECT ? AS project_id, ? AS name) g`, projectId, tag);
    return { tag, cases: row.cases, openBugs: row.open_bugs };
  });
