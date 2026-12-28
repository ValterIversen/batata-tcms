import type { PlanItem, TestPlan } from '../domain/index.ts';
import { toDate, type Db, type Row } from './db.ts';

// PinnedCase é um caso com a versão que vai valer no plano ou na run.
export interface PinnedCase {
  caseId: number;
  versionId: number;
}

const planSelect = 'SELECT p.*, (SELECT COUNT(*) FROM test_plan_items WHERE plan_id = p.id) AS item_count FROM test_plans p';

export const getTestPlan = (db: Db, id: number): TestPlan => planFromRow(db.one(`${planSelect} WHERE p.id = ?`, id));

// planByName encontra o plano pelo nome dentro do projeto, com os ativos primeiro.
export function planByName(db: Db, projectId: number, name: string): TestPlan | null {
  const row = db.find(`${planSelect} WHERE p.project_id = ? AND lower(p.name) = lower(?) ORDER BY p.active DESC, p.id DESC LIMIT 1`,
    projectId, name);
  return row ? planFromRow(row) : null;
}

// listTestPlans devolve os planos do projeto, com a contagem de casos.
export const listTestPlans = (db: Db, projectId: number, onlyActive = false): TestPlan[] =>
  db.all(`${planSelect} WHERE p.project_id = ? ${onlyActive ? 'AND p.active = 1' : ''} ORDER BY p.name COLLATE NOCASE`, projectId)
    .map(planFromRow);

export const createTestPlan = (
  db: Db, projectId: number, name: string, description: string, createdBy: number, now: Date,
): TestPlan =>
  planFromRow(db.one(`
    INSERT INTO test_plans (project_id, name, description, active, created_by, created_at, updated_at)
    VALUES (?, ?, ?, 1, ?, ?, ?)
    RETURNING *`, projectId, name, description, createdBy, now, now));

export function updateTestPlan(db: Db, id: number, name: string, description: string, active: boolean, now: Date): TestPlan {
  db.run('UPDATE test_plans SET name = ?, description = ?, active = ?, updated_at = ? WHERE id = ?', name, description, active, now, id);
  return getTestPlan(db, id);
}

export const deleteTestPlan = (db: Db, id: number): void => db.run('DELETE FROM test_plans WHERE id = ?', id);

// addPlanItems inclui os casos no plano ou troca a versão fixada dos que já
// estiverem lá.
export function addPlanItems(db: Db, planId: number, cases: PinnedCase[]): void {
  db.tx(() => {
    const position = db.value('SELECT COALESCE(MAX(position), -1) + 1 FROM test_plan_items WHERE plan_id = ?', planId);
    cases.forEach(({ caseId, versionId }, i) => {
      db.run(`
        INSERT INTO test_plan_items (plan_id, case_id, version_id, position)
        VALUES (?, ?, ?, ?)
        ON CONFLICT (plan_id, case_id) DO UPDATE SET version_id = excluded.version_id`, planId, caseId, versionId, position + i);
    });
  });
}

export const removePlanItem = (db: Db, planId: number, caseId: number): void =>
  db.run('DELETE FROM test_plan_items WHERE plan_id = ? AND case_id = ?', planId, caseId);

export const listPlanItems = (db: Db, planId: number): PlanItem[] =>
  db.all(`
    SELECT
      i.case_id, i.version_id, i.position, c.seq, c.suite_id, c.archived_at,
      v.version, v.status, v.title, v.priority, v.automated, COALESCE(t.name, '') AS type_name,
      COALESCE((SELECT MAX(version) FROM case_versions WHERE case_id = c.id AND status = 'ready'), 0) AS latest_ready
    FROM test_plan_items i
    JOIN test_cases c ON c.id = i.case_id
    JOIN case_versions v ON v.id = i.version_id
    LEFT JOIN case_types t ON t.id = v.type_id
    WHERE i.plan_id = ?
    ORDER BY i.position, c.seq`, planId).map((row) => ({
    caseId: row.case_id,
    versionId: row.version_id,
    position: row.position,
    seq: row.seq,
    suiteId: row.suite_id,
    archived: row.archived_at !== null,
    version: row.version,
    status: row.status,
    title: row.title,
    priority: row.priority,
    automated: row.automated !== 0,
    typeName: row.type_name,
    latestReady: row.latest_ready,
  }));

const planFromRow = (row: Row): TestPlan => ({
  id: row.id,
  projectId: row.project_id,
  name: row.name,
  description: row.description,
  active: row.active !== 0,
  itemCount: row.item_count ?? 0,
  createdBy: row.created_by,
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
