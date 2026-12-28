import {
  countResult, emptyProgress,
  type Bug, type BugRecord, type CaseRecord, type ExecutionPoint, type ReportFilter, type ResultStatus,
} from '../domain/index.ts';
import { listBugsByExecution } from './bugs.ts';
import { latestVersion } from './cases.ts';
import { toDate, toUnix, type Db } from './db.ts';
import { eachTagVersions, splitIds } from './tags.ts';

const sinceUnix = (since: Date | null): number => (since === null ? 0 : toUnix(since));

const chosenExecutions = `
  SELECT e.id FROM executions e
  JOIN runs r ON r.id = e.run_id
  WHERE r.project_id = :project AND e.created_at >= :since AND (:version = '' OR e.build = :version)`;

// reportCases devolve os casos do projeto com os resultados que cada um teve nas
// execuções do recorte. As tags que valem são as de hoje: mudar um caso de módulo
// leva o histórico junto.
//
// Com dezenas de milhares de casos, o que pesa é trazer linhas do banco. Por isso
// só os casos vêm um a um: as tags e os resultados chegam como uma lista de ids
// por tag e por situação, lida em ordem direto dos índices.
export function reportCases(db: Db, projectId: number, version: string, since: Date | null): CaseRecord[] {
  const byId = new Map<number, CaseRecord>();
  const byVersion = new Map<number, CaseRecord>();
  const rows = db.all(`
    SELECT c.id, v.id AS version_id, v.status, c.archived_at IS NOT NULL AS archived
    FROM test_cases c
    JOIN case_versions v ON v.id = ${latestVersion}
    WHERE c.project_id = ?`, projectId);
  for (const row of rows) {
    const record: CaseRecord = {
      id: row.id, status: row.status, archived: row.archived !== 0, tags: [], results: emptyProgress(),
    };
    byId.set(record.id, record);
    byVersion.set(row.version_id, record);
  }

  // As versões antigas também aparecem na lista de cada tag, e ficam de fora por
  // não estarem em byVersion.
  eachTagVersions(db, projectId, (tag, versionIds) => {
    for (const id of versionIds) byVersion.get(id)?.tags.push(tag);
  });

  const results = db.all(`
    SELECT x.status, group_concat(x.case_id) AS ids
    FROM execution_results x
    WHERE x.execution_id IN (${chosenExecutions})
    GROUP BY x.execution_id, x.status`, { project: projectId, since: sinceUnix(since), version });
  for (const row of results) {
    for (const id of splitIds(row.ids)) {
      const record = byId.get(id);
      if (record) countResult(record.results, row.status);
    }
  }
  return [...byId.values()];
}

// reportExecutions devolve as execuções do recorte, da mais antiga para a mais
// recente. Com tag, conta só os casos dela e deixa de fora as execuções que não
// têm nenhum.
export function reportExecutions(db: Db, projectId: number, filter: ReportFilter, since: Date | null): ExecutionPoint[] {
  const points = new Map<number, ExecutionPoint>();
  const rows = db.all(`
    WITH chosen AS (${chosenExecutions}),
    counts AS (
      SELECT x.execution_id, x.status, COUNT(*) AS total
      FROM execution_results x
      WHERE x.execution_id IN (SELECT id FROM chosen)
        AND (:tag = '' OR EXISTS (
          SELECT 1 FROM test_cases c
          JOIN case_tags t ON t.version_id = ${latestVersion}
          WHERE c.id = x.case_id AND t.tag = :tag
        ))
      GROUP BY x.execution_id, x.status
    )
    SELECT e.id, r.id AS run_id, r.name AS run_name, e.number, e.build, e.status = 'open' AS open, e.created_at,
      n.status, COALESCE(n.total, 0) AS total
    FROM executions e
    JOIN runs r ON r.id = e.run_id
    LEFT JOIN counts n ON n.execution_id = e.id
    WHERE e.id IN (SELECT id FROM chosen) AND (:tag = '' OR n.execution_id IS NOT NULL)
    ORDER BY e.created_at, e.id`,
  { project: projectId, since: sinceUnix(since), version: filter.version, tag: filter.tag });
  // Uma linha por situação.
  for (const row of rows) {
    let point = points.get(row.id);
    if (!point) {
      point = {
        executionId: row.id,
        runId: row.run_id,
        runName: row.run_name,
        number: row.number,
        build: row.build,
        open: row.open !== 0,
        date: toDate(row.created_at),
        progress: emptyProgress(),
      };
      points.set(row.id, point);
    }
    if (row.status !== null) countResult(point.progress, row.status as ResultStatus, row.total);
  }
  return [...points.values()];
}

// reportBugs devolve todos os bugs do projeto com tags e histórico, só com os
// campos que entram no relatório.
export function reportBugs(db: Db, projectId: number): BugRecord[] {
  const bugs = new Map<number, BugRecord>();
  const rows = db.all(`
    SELECT b.id, b.severity, b.status, b.assignee_id, COALESCE(u.name, '') AS assignee,
      b.found_version, b.fixed_version, b.created_at
    FROM bugs b
    LEFT JOIN users u ON u.id = b.assignee_id
    WHERE b.project_id = ?
    ORDER BY b.id`, projectId);
  for (const row of rows) {
    bugs.set(row.id, {
      severity: row.severity,
      status: row.status,
      assigneeId: row.assignee_id,
      assigneeName: row.assignee,
      foundVersion: row.found_version,
      fixedVersion: row.fixed_version,
      createdAt: toDate(row.created_at),
      tags: [],
      events: [],
    });
  }
  const tags = db.all(`
    SELECT t.bug_id, t.tag
    FROM bug_tags t
    JOIN bugs b ON b.id = t.bug_id
    WHERE b.project_id = ?
    ORDER BY t.tag`, projectId);
  for (const row of tags) bugs.get(row.bug_id)?.tags.push(row.tag);
  const events = db.all(`
    SELECT h.bug_id, h.from_status, h.to_status, h.created_at
    FROM bug_events h
    JOIN bugs b ON b.id = h.bug_id
    WHERE b.project_id = ?
    ORDER BY h.id`, projectId);
  for (const row of events) {
    bugs.get(row.bug_id)?.events.push({
      from: row.from_status, to: row.to_status, userName: '', note: '', via: '', createdAt: toDate(row.created_at),
    });
  }
  return [...bugs.values()];
}

// bugsByCaseInExecution agrupa os bugs de uma execução pelo caso de teste, para
// ligar cada falha aos seus bugs.
export function bugsByCaseInExecution(db: Db, executionId: number): Map<number, Bug[]> {
  const byCase = new Map<number, Bug[]>();
  for (const bug of listBugsByExecution(db, executionId)) {
    if (bug.caseId !== null) byCase.set(bug.caseId, [...(byCase.get(bug.caseId) ?? []), bug]);
  }
  return byCase;
}
