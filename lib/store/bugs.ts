import type { Bug, BugEvent, BugFilter, BugStatus, Severity } from '../domain/index.ts';
import { listAttachments } from './attachments.ts';
import { toDate, type Db, type Param, type Row } from './db.ts';
import { splitTags } from './tags.ts';

const bugSelect = `
  SELECT b.*, COALESCE(r.name, '') AS reporter_name, COALESCE(a.name, '') AS assignee_name,
    COALESCE(c.seq, 0) AS case_seq,
    COALESCE((SELECT group_concat(tag, char(31)) FROM (
      SELECT tag FROM bug_tags WHERE bug_id = b.id ORDER BY tag
    )), '') AS tags
  FROM bugs b
  LEFT JOIN users r ON r.id = b.reporter_id
  LEFT JOIN users a ON a.id = b.assignee_id
  LEFT JOIN test_cases c ON c.id = b.case_id`;

export const getBug = (db: Db, id: number): Bug => withAttachments(db, bugFromRow(db.one(`${bugSelect} WHERE b.id = ?`, id)));

// bugBySeq encontra o bug pelo número dentro do projeto.
export const bugBySeq = (db: Db, projectId: number, seq: number): Bug =>
  getBug(db, db.value('SELECT id FROM bugs WHERE project_id = ? AND seq = ?', projectId, seq));

// BugFields são os campos informados ao abrir ou editar um bug.
export interface BugFields {
  title: string;
  description: string;
  steps: string;
  actual: string;
  expected: string;
  severity: Severity;
  status: BugStatus;
  environment: string;
  externalLink: string;
  foundVersion: string;
  fixedVersion: string;
  tags: string[];
  caseId: number | null;
  executionId: number | null;
  reporterId: number | null;
  assigneeId: number | null;
}

// BugChange é quem mudou a situação do bug e por quê, para o histórico.
export interface BugChange {
  userId: number | null;
  note: string;
  via: string;
}

export function createBug(db: Db, projectId: number, bug: BugFields, change: BugChange, now: Date): Bug {
  return db.tx(() => {
    const id = db.value(`
      INSERT INTO bugs (
        project_id, seq, title, description, steps, actual, expected,
        severity, status, environment, external_link,
        case_id, execution_id, reporter_id, assignee_id,
        found_version, fixed_version, created_at, updated_at
      ) VALUES (
        ?, (SELECT COALESCE(MAX(seq), 0) + 1 FROM bugs WHERE project_id = ?),
        ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
      )
      RETURNING id`,
    projectId, projectId, bug.title, bug.description, bug.steps, bug.actual, bug.expected,
    bug.severity, bug.status, bug.environment, bug.externalLink,
    bug.caseId, bug.executionId, bug.reporterId, bug.assigneeId,
    bug.foundVersion, bug.fixedVersion, now, now);
    replaceTags(db, id, bug.tags);
    addEvent(db, id, '', bug.status, change, now);
    return getBug(db, id);
  });
}

// updateBug grava o bug e, se a situação mudou, registra no histórico.
export function updateBug(db: Db, id: number, bug: BugFields, change: BugChange, now: Date): Bug {
  return db.tx(() => {
    const previous: BugStatus = db.value('SELECT status FROM bugs WHERE id = ?', id);
    db.run(`
      UPDATE bugs SET
        title = ?, description = ?, steps = ?, actual = ?, expected = ?, severity = ?, status = ?,
        environment = ?, external_link = ?, assignee_id = ?, found_version = ?, fixed_version = ?, updated_at = ?
      WHERE id = ?`,
    bug.title, bug.description, bug.steps, bug.actual, bug.expected, bug.severity, bug.status,
    bug.environment, bug.externalLink, bug.assigneeId, bug.foundVersion, bug.fixedVersion, now, id);
    replaceTags(db, id, bug.tags);
    if (previous !== bug.status) addEvent(db, id, previous, bug.status, change, now);
    return getBug(db, id);
  });
}

function replaceTags(db: Db, bugId: number, tags: string[]): void {
  db.run('DELETE FROM bug_tags WHERE bug_id = ?', bugId);
  for (const tag of tags) db.run('INSERT INTO bug_tags (bug_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING', bugId, tag);
}

function addEvent(db: Db, bugId: number, from: BugStatus | '', to: BugStatus, change: BugChange, now: Date): void {
  db.run(`
    INSERT INTO bug_events (bug_id, user_id, from_status, to_status, note, via, created_at)
    VALUES (?, ?, ?, ?, ?, ?, ?)`, bugId, change.userId, from, to, change.note, change.via, now);
}

// listBugEvents devolve o histórico do bug, do mais recente para o mais antigo.
export const listBugEvents = (db: Db, bugId: number): BugEvent[] =>
  db.all(`
    SELECT e.*, COALESCE(u.name, '') AS user_name
    FROM bug_events e
    LEFT JOIN users u ON u.id = e.user_id
    WHERE e.bug_id = ?
    ORDER BY e.id DESC`, bugId).map((row) => ({
    from: row.from_status,
    to: row.to_status,
    userName: row.user_name,
    note: row.note,
    via: row.via,
    createdAt: toDate(row.created_at),
  }));

// listVersions reúne as versões já usadas no projeto, em runs, em bugs e nas
// mudanças registradas na documentação, da mais nova para a mais antiga. Vale a
// primeira vez que cada uma apareceu, que segue a ordem das entregas mesmo quando
// alguém volta a testar uma versão antiga. Serve de sugestão nos formulários e de
// filtro.
export const listVersions = (db: Db, projectId: number): string[] =>
  db.all(`
    SELECT version FROM (
      SELECT build AS version, created_at AS used_at FROM runs WHERE project_id = :project
      UNION ALL
      SELECT e.build, e.created_at FROM executions e JOIN runs r ON r.id = e.run_id WHERE r.project_id = :project
      UNION ALL
      SELECT found_version, created_at FROM bugs WHERE project_id = :project
      UNION ALL
      SELECT fixed_version, updated_at FROM bugs WHERE project_id = :project
      UNION ALL
      SELECT v.system_version, v.created_at FROM doc_versions v JOIN doc_pages d ON d.id = v.page_id
      WHERE d.project_id = :project AND v.number IS NOT NULL
    )
    WHERE version <> ''
    GROUP BY version
    ORDER BY MIN(used_at) DESC, version DESC`, { project: projectId }).map((row) => row.version);

// countBugsByStatus conta os bugs do projeto em uma situação.
export const countBugsByStatus = (db: Db, projectId: number, status: BugStatus): number =>
  db.value('SELECT COUNT(*) FROM bugs WHERE project_id = ? AND status = ?', projectId, status);

export const deleteBug = (db: Db, id: number): void => db.run('DELETE FROM bugs WHERE id = ?', id);

const severityOrder = "CASE b.severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END";

// listBugsByExecution devolve os bugs de uma execução, com os anexos, dos mais
// graves para os menos graves — a ordem que o bug report usa.
export const listBugsByExecution = (db: Db, executionId: number): Bug[] =>
  db.all(`${bugSelect} WHERE b.execution_id = ? ORDER BY ${severityOrder}, b.seq`, executionId)
    .map((row) => withAttachments(db, bugFromRow(row)));

// listBugs aplica os filtros da tela de bugs. Os anexos não vêm.
export function listBugs(db: Db, projectId: number, filter: BugFilter): Bug[] {
  const { where, params } = bugWhere(projectId, filter);
  let sql = `${bugSelect} ${where} ORDER BY
    CASE b.status WHEN 'open' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END, ${severityOrder}, b.seq DESC`;
  if (filter.limit) {
    sql += ' LIMIT ? OFFSET ?';
    params.push(filter.limit, filter.offset ?? 0);
  }
  return db.all(sql, ...params).map(bugFromRow);
}

// countBugs conta os bugs do filtro, ignorando a paginação.
export function countBugs(db: Db, projectId: number, filter: BugFilter): number {
  const { where, params } = bugWhere(projectId, filter);
  return db.value(`SELECT COUNT(*) FROM bugs b ${where}`, ...params);
}

function bugWhere(projectId: number, filter: BugFilter): { where: string; params: Param[] } {
  const conditions = ['b.project_id = ?'];
  const params: Param[] = [projectId];
  const add = (condition: string, ...values: Param[]) => {
    conditions.push(condition);
    params.push(...values);
  };
  if (filter.status) add('b.status = ?', filter.status);
  if (filter.severity) add('b.severity = ?', filter.severity);
  if (filter.assigneeId) add('b.assignee_id = ?', filter.assigneeId);
  if (filter.executionId) add('b.execution_id = ?', filter.executionId);
  if (filter.caseId) add('b.case_id = ?', filter.caseId);
  if (filter.tag) add('EXISTS (SELECT 1 FROM bug_tags bt WHERE bt.bug_id = b.id AND bt.tag = ?)', filter.tag);
  // A versão vale tanto para onde o bug apareceu quanto para a correção.
  if (filter.version) add('(b.found_version = ? OR b.fixed_version = ?)', filter.version, filter.version);
  const query = filter.query?.trim();
  if (query) {
    // Busca pelo título, pela descrição ou pelo número do bug.
    add(`(
      lower(b.title) LIKE '%' || lower(?) || '%'
      OR lower(b.description) LIKE '%' || lower(?) || '%'
      OR CAST(b.seq AS TEXT) = ?
      OR upper(?) = (SELECT key FROM projects WHERE id = b.project_id) || '-B' || b.seq
    )`, query, query, query.replace(/^#/, ''), query);
  }
  return { where: `WHERE ${conditions.join(' AND ')}`, params };
}

function withAttachments(db: Db, bug: Bug): Bug {
  bug.attachments = listAttachments(db, 'bug', bug.id);
  return bug;
}

const bugFromRow = (row: Row): Bug => ({
  id: row.id,
  projectId: row.project_id,
  seq: row.seq,
  title: row.title,
  description: row.description,
  steps: row.steps,
  actual: row.actual,
  expected: row.expected,
  severity: row.severity,
  status: row.status,
  environment: row.environment,
  externalLink: row.external_link,
  tags: splitTags(row.tags),
  foundVersion: row.found_version,
  fixedVersion: row.fixed_version,
  caseId: row.case_id,
  caseSeq: row.case_seq,
  executionId: row.execution_id,
  reporterId: row.reporter_id,
  reporterName: row.reporter_name,
  assigneeId: row.assignee_id,
  assigneeName: row.assignee_name,
  attachments: [],
  createdAt: toDate(row.created_at),
  updatedAt: toDate(row.updated_at),
});
