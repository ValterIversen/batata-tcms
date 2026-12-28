import { TagInUseError, type TagLinks, type TagUsage } from '../domain/index.ts';
import { latestVersion } from './cases.ts';
import type { Db } from './db.ts';

// splitTags lê as tags que o group_concat juntou com char(31).
export const splitTags = (joined: string): string[] => (joined === '' ? [] : joined.split('\x1f'));

export const splitIds = (joined: string): number[] => String(joined).split(',').map(Number);

// listTags lista o registro de tags do projeto, em ordem alfabética.
export const listTags = (db: Db, projectId: number): string[] =>
  db.all('SELECT name FROM tags WHERE project_id = ? ORDER BY name', projectId).map((row) => row.name);

// listCaseTags lista as tags usadas nos casos do projeto. Parte do registro e
// confere, tag por tag, se algum caso a usa: varrer todas as tags dos casos ficava
// caro em projetos grandes. O CROSS JOIN fixa a ordem da tag para o caso; sem ele,
// uma tag sem uso podia percorrer o projeto todo.
export const listCaseTags = (db: Db, projectId: number): string[] =>
  db.all(`
    SELECT g.name
    FROM tags g
    WHERE g.project_id = :project AND EXISTS (
      SELECT 1
      FROM case_tags t
      CROSS JOIN case_versions v ON v.id = t.version_id
      CROSS JOIN test_cases c ON c.id = v.case_id
      WHERE t.tag = g.name AND c.project_id = :project
    )
    ORDER BY g.name`, { project: projectId }).map((row) => row.name);

// listBugTags lista as tags usadas nos bugs do projeto.
export const listBugTags = (db: Db, projectId: number): string[] =>
  db.all(`
    SELECT g.name
    FROM tags g
    WHERE g.project_id = :project AND EXISTS (
      SELECT 1
      FROM bug_tags t
      CROSS JOIN bugs b ON b.id = t.bug_id
      WHERE t.tag = g.name AND b.project_id = :project
    )
    ORDER BY g.name`, { project: projectId }).map((row) => row.name);

// listTagUsage devolve o registro com o uso atual de cada tag. Os casos são lidos
// uma vez só e cruzados com as tags aqui: contar no banco, tag por tag, buscava de
// novo a última versão dos mesmos casos. O CROSS JOIN fixa a ordem da tag para o
// item, que o SQLite nem sempre escolhe.
export function listTagUsage(db: Db, projectId: number): TagUsage[] {
  const usage = new Map<string, TagUsage>();
  const rows = db.all(`
    SELECT g.name,
      (SELECT COUNT(*) FROM bug_tags t CROSS JOIN bugs b ON b.id = t.bug_id
        WHERE t.tag = g.name AND b.project_id = g.project_id) AS bugs,
      (SELECT COUNT(*) FROM doc_tags t CROSS JOIN doc_pages d ON d.id = t.page_id
        WHERE t.tag = g.name AND d.project_id = g.project_id AND d.archived_at IS NULL) AS docs,
      EXISTS (SELECT 1 FROM doc_tags t CROSS JOIN doc_pages d ON d.id = t.page_id
        WHERE t.tag = g.name AND d.project_id = g.project_id) AS in_docs
    FROM tags g
    WHERE g.project_id = ?
    ORDER BY g.name`, projectId);
  for (const row of rows) {
    usage.set(row.name, { name: row.name, cases: 0, bugs: row.bugs, docs: row.docs, inUse: row.in_docs !== 0 || row.bugs > 0 });
  }

  // A última versão de cada caso, e se ele está arquivado.
  const archived = new Map(db.all(`
    SELECT COALESCE(${latestVersion}, 0) AS version_id, c.archived_at IS NOT NULL AS archived
    FROM test_cases c
    WHERE c.project_id = ?`, projectId).map((row) => [row.version_id as number, row.archived !== 0]));
  eachTagVersions(db, projectId, (tag, versionIds) => {
    const item = usage.get(tag);
    if (!item) return;
    for (const id of versionIds) {
      const old = archived.get(id);
      if (old === undefined) continue;
      item.inUse = true;
      if (!old) item.cases++;
    }
  });
  return [...usage.values()];
}

// eachTagVersions percorre as tags do projeto com as versões de caso que usam cada
// uma, inclusive as antigas.
export function eachTagVersions(db: Db, projectId: number, visit: (tag: string, versionIds: number[]) => void): void {
  const rows = db.all(`
    SELECT g.name, group_concat(t.version_id) AS ids
    FROM tags g
    CROSS JOIN case_tags t ON t.tag = g.name
    WHERE g.project_id = ?
    GROUP BY g.name`, projectId);
  for (const row of rows) visit(row.name, splitIds(row.ids));
}

// taggedCases parte da tag g para chegar aos casos cuja versão mais recente a usa.
// O CROSS JOIN fixa essa ordem: sem ele o SQLite pode percorrer todos os casos do
// projeto.
export const taggedCases = `
  FROM case_tags t
  CROSS JOIN case_versions v ON v.id = t.version_id
  CROSS JOIN test_cases c ON c.id = v.case_id
  WHERE t.tag = g.name AND c.project_id = g.project_id AND v.id = ${latestVersion}`;

// listTagLinks acha os casos ativos e os bugs em aberto de cada tag da lista. As
// tags vão em JSON porque um projeto grande tem mais regras do que cabem em
// parâmetros.
export function listTagLinks(db: Db, projectId: number, tags: string[]): Map<string, TagLinks> {
  const links = new Map<string, TagLinks>();
  if (tags.length === 0) return links;
  const linkOf = (tag: string): TagLinks => {
    let link = links.get(tag);
    if (!link) links.set(tag, (link = { cases: [], bugs: [] }));
    return link;
  };
  const params = { project: projectId, tags: JSON.stringify(tags) };
  const cases = db.all(`
    SELECT g.value AS tag, c.id, c.seq, v.title
    FROM json_each(:tags) g
    CROSS JOIN case_tags t ON t.tag = g.value
    CROSS JOIN case_versions v ON v.id = t.version_id
    CROSS JOIN test_cases c ON c.id = v.case_id
    WHERE c.project_id = :project AND c.archived_at IS NULL AND v.id = ${latestVersion}`, params);
  for (const { tag, id, seq, title } of cases) linkOf(tag).cases.push({ id, seq, title });
  const bugs = db.all(`
    SELECT g.value AS tag, b.id
    FROM json_each(:tags) g
    CROSS JOIN bug_tags t ON t.tag = g.value
    CROSS JOIN bugs b ON b.id = t.bug_id
    WHERE b.project_id = :project AND b.status IN ('open', 'in_progress')`, params);
  for (const { tag, id } of bugs) linkOf(tag).bugs.push(id);
  return links;
}

// deleteTag tira do registro uma tag que nada usa. Versões antigas de um caso
// guardam a tag que tinham, porque são histórico.
export function deleteTag(db: Db, projectId: number, name: string): void {
  const inUse = db.value(`
    SELECT EXISTS (SELECT 1 ${taggedCases})
      OR EXISTS (SELECT 1 FROM bug_tags t JOIN bugs b ON b.id = t.bug_id WHERE t.tag = g.name AND b.project_id = g.project_id)
      OR EXISTS (SELECT 1 FROM doc_tags t JOIN doc_pages d ON d.id = t.page_id WHERE t.tag = g.name AND d.project_id = g.project_id)
    FROM tags g
    WHERE g.project_id = ? AND g.name = ?`, projectId, name);
  if (inUse) throw new TagInUseError();
  db.run('DELETE FROM tags WHERE project_id = ? AND name = ?', projectId, name);
}
