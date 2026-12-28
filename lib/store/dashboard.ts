import type { BugStatus, Progress, Severity, User } from '../domain/index.ts';
import type { Db } from './db.ts';
import { executionProgress } from './runs.ts';

// visibleProject limita a consulta aos projetos ativos que a pessoa enxerga. O
// Root vê todos. Espera o projeto com o apelido "p".
const visibleProject = `p.archived_at IS NULL AND (:root = 1 OR EXISTS (
  SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.user_id = :user
))`;

export interface DashboardProject {
  id: number;
  key: string;
  name: string;
}

// OpenExecutionItem é uma execução em andamento, com o que o início precisa para
// levar direto até ela. mine conta os casos pendentes de quem está vendo.
export interface OpenExecutionItem {
  project: DashboardProject;
  run: { id: number; name: string; environment: string };
  execution: { id: number; number: number; progress: Progress };
  mine: number;
}

// openExecutionsFor lista as execuções em andamento que a pessoa enxerga, com as
// que têm casos dela primeiro.
export const openExecutionsFor = (db: Db, user: User, limit: number): OpenExecutionItem[] =>
  db.all(`
    SELECT p.id AS project_id, p.key, p.name, r.id AS run_id, r.name AS run_name, r.environment, e.id, e.number, (
      SELECT COUNT(*) FROM execution_results er
      WHERE er.execution_id = e.id AND er.status = 'not_run' AND er.assignee_id = :user
    ) AS mine
    FROM executions e
    JOIN runs r ON r.id = e.run_id
    JOIN projects p ON p.id = r.project_id
    WHERE e.status = 'open' AND r.archived_at IS NULL AND ${visibleProject}
    ORDER BY mine > 0 DESC, e.created_at DESC, e.id DESC
    LIMIT :limit`, { user: user.id, root: user.isRoot, limit }).map((row) => ({
    project: { id: row.project_id, key: row.key, name: row.name },
    run: { id: row.run_id, name: row.run_name, environment: row.environment },
    execution: { id: row.id, number: row.number, progress: executionProgress(db, row.id) },
    mine: row.mine,
  }));

// PendingBugItem é um bug ainda sem solução, com o projeto a que pertence.
export interface PendingBugItem {
  project: DashboardProject;
  bug: { id: number; seq: number; title: string; severity: Severity; status: BugStatus };
}

// pendingBugsFor lista os bugs sem solução mais recentes que a pessoa enxerga.
export const pendingBugsFor = (db: Db, user: User, limit: number): PendingBugItem[] =>
  db.all(`
    SELECT p.id AS project_id, p.key, p.name, b.id, b.seq, b.title, b.severity, b.status
    FROM bugs b
    JOIN projects p ON p.id = b.project_id
    WHERE b.status IN ('open', 'in_progress') AND ${visibleProject}
    ORDER BY b.created_at DESC, b.id DESC
    LIMIT :limit`, { user: user.id, root: user.isRoot, limit }).map((row) => ({
    project: { id: row.project_id, key: row.key, name: row.name },
    bug: { id: row.id, seq: row.seq, title: row.title, severity: row.severity, status: row.status },
  }));
