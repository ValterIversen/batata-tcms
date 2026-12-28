import type { Suite } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

export const listSuites = (db: Db, projectId: number): Suite[] =>
  db.all('SELECT * FROM suites WHERE project_id = ? ORDER BY position, name COLLATE NOCASE', projectId).map(suiteFromRow);

export const getSuite = (db: Db, id: number): Suite => suiteFromRow(db.one('SELECT * FROM suites WHERE id = ?', id));

export const createSuite = (db: Db, projectId: number, parentId: number | null, name: string, now: Date): Suite =>
  suiteFromRow(db.one(`
    INSERT INTO suites (project_id, parent_id, name, position, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?)
    RETURNING *`, projectId, parentId, name, nextSuitePosition(db, projectId, parentId), now, now));

export const renameSuite = (db: Db, id: number, name: string, now: Date): void =>
  db.run('UPDATE suites SET name = ?, updated_at = ? WHERE id = ?', name, now, id);

export const moveSuite = (db: Db, id: number, parentId: number | null, position: number, now: Date): void =>
  db.run('UPDATE suites SET parent_id = ?, position = ?, updated_at = ? WHERE id = ?', parentId, position, now, id);

export const deleteSuite = (db: Db, id: number): void => db.run('DELETE FROM suites WHERE id = ?', id);

// suiteIsEmpty diz se a suíte pode ser excluída sem levar junto subpastas ou
// casos. Conta também os arquivados: excluir a suíte os apagaria em cascata,
// junto com os resultados que eles já têm.
export const suiteIsEmpty = (db: Db, id: number): boolean =>
  db.value(`SELECT NOT EXISTS (SELECT 1 FROM suites WHERE parent_id = :id)
    AND NOT EXISTS (SELECT 1 FROM test_cases WHERE suite_id = :id)`, { id }) === 1;

// nextSuitePosition devolve a próxima posição livre dentro de um pai.
export const nextSuitePosition = (db: Db, projectId: number, parentId: number | null): number =>
  db.value('SELECT COALESCE(MAX(position), -1) + 1 FROM suites WHERE project_id = ? AND parent_id IS ?', projectId, parentId);

// suiteTree lista a suíte informada e todas as que estão dentro dela.
export const suiteTree = `WITH RECURSIVE tree(id) AS (
  SELECT ?
  UNION
  SELECT s.id FROM suites s JOIN tree t ON s.parent_id = t.id
)`;

// archiveSuite arquiva a suíte com tudo que está dentro dela. O que já estava
// arquivado mantém o horário antigo, e por isso não volta em restoreSuite.
export function archiveSuite(db: Db, id: number, now: Date): void {
  db.tx(() => {
    db.run(`${suiteTree}
      UPDATE suites SET archived_at = ?, updated_at = ?
      WHERE id IN (SELECT id FROM tree) AND archived_at IS NULL`, id, now, now);
    db.run(`${suiteTree}
      UPDATE test_cases SET archived_at = ?, updated_at = ?
      WHERE suite_id IN (SELECT id FROM tree) AND archived_at IS NULL`, id, now, now);
  });
}

// restoreSuite desfaz o archiveSuite: volta só o que foi arquivado junto.
export function restoreSuite(db: Db, id: number, now: Date): void {
  db.tx(() => {
    const archivedAt: number | null = db.value('SELECT archived_at FROM suites WHERE id = ?', id);
    if (archivedAt === null) return;
    db.run(`${suiteTree}
      UPDATE suites SET archived_at = NULL, updated_at = ?
      WHERE id IN (SELECT id FROM tree) AND archived_at = ?`, id, now, archivedAt);
    db.run(`${suiteTree}
      UPDATE test_cases SET archived_at = NULL, updated_at = ?
      WHERE suite_id IN (SELECT id FROM tree) AND archived_at = ?`, id, now, archivedAt);
  });
}

// caseCountsBySuite conta os casos de cada suíte do projeto.
export const caseCountsBySuite = (db: Db, projectId: number, includeArchived: boolean): Map<number, number> =>
  new Map(db.all(`
    SELECT suite_id, COUNT(*) AS total
    FROM test_cases
    WHERE project_id = ? ${includeArchived ? '' : 'AND archived_at IS NULL'}
    GROUP BY suite_id`, projectId).map((row) => [row.suite_id, row.total]));

const suiteFromRow = (row: Row): Suite => ({
  id: row.id,
  projectId: row.project_id,
  parentId: row.parent_id,
  name: row.name,
  position: row.position,
  archived: row.archived_at !== null,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
