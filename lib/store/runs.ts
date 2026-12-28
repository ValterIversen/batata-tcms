import {
  countResult, emptyProgress, isExecuted,
  type Assignee, type Execution, type Progress, type Result, type ResultStatus, type Run, type RunCase, type StepResult,
} from '../domain/index.ts';
import { listAttachments } from './attachments.ts';
import { nullDate, toDate, type Db, type Row } from './db.ts';
import type { PinnedCase } from './plans.ts';

// --- Runs ---

const runSelect = 'SELECT r.*, (SELECT COUNT(*) FROM run_cases WHERE run_id = r.id) AS case_count FROM runs r';

export function getRun(db: Db, id: number): Run {
  const run = runFromRow(db.one(`${runSelect} WHERE r.id = ?`, id));
  run.assignees = runAssignees(db, id);
  return run;
}

const runAssignees = (db: Db, runId: number): Assignee[] =>
  db.all(`
    SELECT u.id, u.name
    FROM run_assignees ra
    JOIN users u ON u.id = ra.user_id
    WHERE ra.run_id = ? AND u.active = 1
    ORDER BY u.name COLLATE NOCASE`, runId).map(({ id, name }) => ({ id, name }));

// runByName encontra a run pelo nome dentro do projeto, ignorando a caixa. A API
// usa isso para reaproveitar a run a cada rodada do pipeline.
export function runByName(db: Db, projectId: number, name: string): Run | null {
  const row = db.find(`
    SELECT id FROM runs
    WHERE project_id = ? AND lower(name) = lower(?) AND archived_at IS NULL
    ORDER BY id DESC LIMIT 1`, projectId, name);
  return row ? getRun(db, row.id) : null;
}

// setRunAssignees troca a lista de responsáveis da run.
export function setRunAssignees(db: Db, runId: number, userIds: number[]): void {
  db.tx(() => {
    db.run('DELETE FROM run_assignees WHERE run_id = ?', runId);
    for (const userId of userIds) db.run('INSERT INTO run_assignees (run_id, user_id) VALUES (?, ?)', runId, userId);
  });
}

export const listRuns = (db: Db, projectId: number, includeArchived: boolean): Run[] =>
  db.all(`${runSelect} WHERE r.project_id = ? ${includeArchived ? '' : 'AND r.archived_at IS NULL'} ORDER BY r.created_at DESC`, projectId)
    .map(runFromRow);

// RunFields são os campos informados ao criar ou editar a run.
export interface RunFields {
  name: string;
  description: string;
  environment: string;
  build: string;
}

export const createRun = (db: Db, projectId: number, run: RunFields, createdBy: number, now: Date): Run =>
  runFromRow(db.one(`
    INSERT INTO runs (project_id, name, description, environment, build, created_by, created_at, updated_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?)
    RETURNING *`, projectId, run.name, run.description, run.environment, run.build, createdBy, now, now));

export function updateRun(db: Db, id: number, run: RunFields, now: Date): Run {
  db.run('UPDATE runs SET name = ?, description = ?, environment = ?, build = ?, updated_at = ? WHERE id = ?',
    run.name, run.description, run.environment, run.build, now, id);
  return getRun(db, id);
}

export const setRunArchived = (db: Db, id: number, archivedAt: Date | null, now: Date): void =>
  db.run('UPDATE runs SET archived_at = ?, updated_at = ? WHERE id = ?', archivedAt, now, id);

export const deleteRun = (db: Db, id: number): void => db.run('DELETE FROM runs WHERE id = ?', id);

const countRunCases = (db: Db, runId: number): number => db.value('SELECT COUNT(*) FROM run_cases WHERE run_id = ?', runId);

// addRunCases inclui os casos na run, ou troca a versão dos que já estão nela, e
// devolve quantos são novos.
export function addRunCases(db: Db, runId: number, cases: PinnedCase[]): number {
  return db.tx(() => {
    const before = countRunCases(db, runId);
    const position = db.value('SELECT COALESCE(MAX(position), -1) + 1 FROM run_cases WHERE run_id = ?', runId);
    cases.forEach(({ caseId, versionId }, i) => {
      db.run(`
        INSERT INTO run_cases (run_id, case_id, version_id, position)
        VALUES (?, ?, ?, ?)
        ON CONFLICT (run_id, case_id) DO UPDATE SET version_id = excluded.version_id`, runId, caseId, versionId, position + i);
    });
    return countRunCases(db, runId) - before;
  });
}

export const removeRunCase = (db: Db, runId: number, caseId: number): void =>
  db.run('DELETE FROM run_cases WHERE run_id = ? AND case_id = ?', runId, caseId);

export const listRunCases = (db: Db, runId: number): RunCase[] =>
  db.all(`
    SELECT
      rc.case_id, rc.version_id, rc.position, c.seq, c.suite_id,
      v.version, v.title, v.priority, v.automated, COALESCE(t.name, '') AS type_name
    FROM run_cases rc
    JOIN test_cases c ON c.id = rc.case_id
    JOIN case_versions v ON v.id = rc.version_id
    LEFT JOIN case_types t ON t.id = v.type_id
    WHERE rc.run_id = ?
    ORDER BY rc.position, c.seq`, runId).map((row) => ({
    caseId: row.case_id,
    versionId: row.version_id,
    position: row.position,
    seq: row.seq,
    suiteId: row.suite_id,
    version: row.version,
    title: row.title,
    priority: row.priority,
    automated: row.automated !== 0,
    typeName: row.type_name,
  }));

const runFromRow = (row: Row): Run => ({
  id: row.id,
  projectId: row.project_id,
  name: row.name,
  description: row.description,
  environment: row.environment,
  build: row.build,
  createdBy: row.created_by,
  archived: row.archived_at !== null,
  archivedAt: nullDate(row.archived_at),
  caseCount: row.case_count ?? 0,
  assignees: [],
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});

// --- Execuções ---

// createExecution abre uma execução numerada e já cria as linhas de resultado de
// todos os casos da run, tudo em uma transação.
export function createExecution(db: Db, runId: number, build: string, createdBy: number, now: Date): Execution {
  return db.tx(() => {
    const id = db.value(`
      INSERT INTO executions (run_id, number, status, build, created_by, created_at, updated_at)
      VALUES (?, (SELECT COALESCE(MAX(number), 0) + 1 FROM executions WHERE run_id = ?), 'open', ?, ?, ?, ?)
      RETURNING id`, runId, runId, build, createdBy, now, now);
    // Com responsáveis na run, os casos são divididos em rodízio entre eles.
    const assignees = runAssignees(db, runId);
    listRunCases(db, runId).forEach((runCase, i) => {
      db.run(`
        INSERT INTO execution_results (execution_id, case_id, version_id, position, status, assignee_id, created_at, updated_at)
        VALUES (?, ?, ?, ?, 'not_run', ?, ?, ?)`,
      id, runCase.caseId, runCase.versionId, runCase.position, assignees[i % assignees.length]?.id, now, now);
    });
    return getExecution(db, id);
  });
}

export const getExecution = (db: Db, id: number): Execution =>
  executionFromRow(db, db.one('SELECT * FROM executions WHERE id = ?', id));

export const listExecutions = (db: Db, runId: number): Execution[] =>
  db.all('SELECT * FROM executions WHERE run_id = ? ORDER BY number DESC', runId).map((row) => executionFromRow(db, row));

// openExecution devolve a execução aberta mais recente de uma run, se houver.
export function openExecution(db: Db, runId: number): Execution | null {
  const row = db.find("SELECT * FROM executions WHERE run_id = ? AND status = 'open' ORDER BY number DESC LIMIT 1", runId);
  return row ? executionFromRow(db, row) : null;
}

// executionProgress resume os resultados por status.
export function executionProgress(db: Db, executionId: number): Progress {
  const progress = emptyProgress();
  const rows = db.all('SELECT status, COUNT(*) AS total FROM execution_results WHERE execution_id = ? GROUP BY status', executionId);
  for (const row of rows) countResult(progress, row.status, row.total);
  return progress;
}

export const closeExecution = (db: Db, id: number, now: Date): void =>
  db.run("UPDATE executions SET status = 'closed', closed_at = ?, updated_at = ? WHERE id = ?", now, now, id);

const executionFromRow = (db: Db, row: Row): Execution => ({
  id: row.id,
  runId: row.run_id,
  number: row.number,
  status: row.status,
  build: row.build,
  createdBy: row.created_by,
  closedAt: nullDate(row.closed_at),
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
  progress: executionProgress(db, row.id),
});

// --- Resultados ---

const resultSelect = `
  SELECT
    r.*, c.seq, v.version, v.title, v.priority, v.automated,
    COALESCE(u.name, '') AS assignee_name, COALESCE(e.name, '') AS executed_by_name
  FROM execution_results r
  JOIN test_cases c ON c.id = r.case_id
  JOIN case_versions v ON v.id = r.version_id
  LEFT JOIN users u ON u.id = r.assignee_id
  LEFT JOIN users e ON e.id = r.executed_by`;

export const getResult = (db: Db, id: number): Result => hydrate(db, db.one(`${resultSelect} WHERE r.id = ?`, id));

export const getResultByCase = (db: Db, executionId: number, caseId: number): Result =>
  hydrate(db, db.one(`${resultSelect} WHERE r.execution_id = ? AND r.case_id = ?`, executionId, caseId));

// listResults devolve os resultados da execução, sem passos nem anexos: a
// listagem lateral não precisa deles.
export const listResults = (db: Db, executionId: number): Result[] =>
  db.all(`${resultSelect} WHERE r.execution_id = ? ORDER BY r.position, c.seq`, executionId).map(resultFromRow);

// recordResult grava o status, o comentário e os resultados por passo.
export function recordResult(
  db: Db, resultId: number,
  result: { status: ResultStatus; comment: string; steps: StepResult[]; executedBy: number | null; via: string }, now: Date,
): void {
  db.tx(() => {
    db.run('UPDATE execution_results SET status = ?, comment = ?, executed_by = ?, executed_at = ?, via = ?, updated_at = ? WHERE id = ?',
      result.status, result.comment, result.executedBy, isExecuted(result.status) ? now : null, result.via, now, resultId);
    db.run('DELETE FROM execution_step_results WHERE result_id = ?', resultId);
    for (const step of result.steps) {
      db.run('INSERT INTO execution_step_results (result_id, position, status) VALUES (?, ?, ?)', resultId, step.position, step.status);
    }
  });
}

export const assignResult = (db: Db, resultId: number, assigneeId: number | null, now: Date): void =>
  db.run('UPDATE execution_results SET assignee_id = ?, updated_at = ? WHERE id = ?', assigneeId, now, resultId);

// addMissingResults inclui casos em uma execução já aberta, pulando os que ela já
// tem.
export function addMissingResults(db: Db, executionId: number, cases: PinnedCase[], now: Date): void {
  db.tx(() => {
    for (const { caseId, versionId } of cases) {
      db.run(`
        INSERT INTO execution_results (execution_id, case_id, version_id, position, status, created_at, updated_at)
        SELECT :execution, :case, :version, COALESCE(MAX(position), -1) + 1, 'not_run', :now, :now
        FROM execution_results WHERE execution_id = :execution
        ON CONFLICT (execution_id, case_id) DO NOTHING`, { execution: executionId, case: caseId, version: versionId, now });
    }
  });
}

function hydrate(db: Db, row: Row): Result {
  const result = resultFromRow(row);
  result.steps = db.all('SELECT position, status FROM execution_step_results WHERE result_id = ? ORDER BY position', result.id)
    .map(({ position, status }) => ({ position, status }));
  result.attachments = listAttachments(db, 'result', result.id);
  return result;
}

const resultFromRow = (row: Row): Result => ({
  id: row.id,
  executionId: row.execution_id,
  caseId: row.case_id,
  versionId: row.version_id,
  position: row.position,
  status: row.status,
  comment: row.comment,
  assigneeId: row.assignee_id,
  assigneeName: row.assignee_name,
  executedBy: row.executed_by,
  executedByName: row.executed_by_name,
  executedAt: nullDate(row.executed_at),
  via: row.via,
  updatedAt: toDate(row.updated_at),
  seq: row.seq,
  version: row.version,
  title: row.title,
  priority: row.priority,
  automated: row.automated !== 0,
  steps: [],
  attachments: [],
});
