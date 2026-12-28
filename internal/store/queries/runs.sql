-- name: GetRun :one
SELECT * FROM runs WHERE id = ?;

-- name: ListRuns :many
SELECT * FROM runs
WHERE project_id = ? AND (sqlc.arg(include_archived) = 1 OR archived_at IS NULL)
ORDER BY created_at DESC;

-- name: CreateRun :one
INSERT INTO runs (project_id, name, description, environment, build, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateRun :one
UPDATE runs SET name = ?, description = ?, environment = ?, build = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: SetRunArchived :exec
UPDATE runs SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: DeleteRun :exec
DELETE FROM runs WHERE id = ?;

-- name: AddRunCase :exec
INSERT INTO run_cases (run_id, case_id, version_id, position)
VALUES (?, ?, ?, ?)
ON CONFLICT (run_id, case_id) DO UPDATE SET version_id = excluded.version_id;

-- name: RemoveRunCase :exec
DELETE FROM run_cases WHERE run_id = ? AND case_id = ?;

-- name: CountRunCases :one
SELECT COUNT(*) FROM run_cases WHERE run_id = ?;

-- name: NextRunCasePosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM run_cases WHERE run_id = ?;

-- name: ListRunCases :many
SELECT
    rc.run_id, rc.case_id, rc.version_id, rc.position,
    c.seq, c.suite_id,
    v.version, v.title, v.priority, v.automated,
    COALESCE(t.name, '') AS type_name
FROM run_cases rc
JOIN test_cases c ON c.id = rc.case_id
JOIN case_versions v ON v.id = rc.version_id
LEFT JOIN case_types t ON t.id = v.type_id
WHERE rc.run_id = ?
ORDER BY rc.position, c.seq;

-- name: ListRunAssignees :many
SELECT u.id, u.name
FROM run_assignees ra
JOIN users u ON u.id = ra.user_id
WHERE ra.run_id = ? AND u.active = 1
ORDER BY u.name COLLATE NOCASE;

-- name: DeleteRunAssignees :exec
DELETE FROM run_assignees WHERE run_id = ?;

-- name: AddRunAssignee :exec
INSERT INTO run_assignees (run_id, user_id) VALUES (?, ?);

-- name: GetExecution :one
SELECT * FROM executions WHERE id = ?;

-- name: ListExecutions :many
SELECT * FROM executions WHERE run_id = ? ORDER BY number DESC;

-- name: NextExecutionNumber :one
SELECT COALESCE(MAX(number), 0) + 1 FROM executions WHERE run_id = ?;

-- name: CreateExecution :one
INSERT INTO executions (run_id, number, status, build, created_by, created_at, updated_at)
VALUES (?, ?, 'open', ?, ?, ?, ?)
RETURNING *;

-- name: CloseExecution :exec
UPDATE executions SET status = 'closed', closed_at = ?, updated_at = ? WHERE id = ?;

-- name: CreateExecutionResult :exec
INSERT INTO execution_results (
    execution_id, case_id, version_id, position, status, assignee_id, created_at, updated_at
) VALUES (?, ?, ?, ?, 'not_run', ?, ?, ?);

-- name: GetExecutionResult :one
SELECT * FROM execution_results WHERE id = ?;

-- name: GetExecutionResultByCase :one
SELECT * FROM execution_results WHERE execution_id = ? AND case_id = ?;

-- name: UpdateExecutionResult :exec
UPDATE execution_results SET
    status = ?,
    comment = ?,
    executed_by = ?,
    executed_at = ?,
    via = ?,
    updated_at = ?
WHERE id = ?;

-- name: AssignExecutionResult :exec
UPDATE execution_results SET assignee_id = ?, updated_at = ? WHERE id = ?;

-- name: ListExecutionResults :many
SELECT
    r.id, r.execution_id, r.case_id, r.version_id, r.position, r.status,
    r.comment, r.assignee_id, r.executed_by, r.executed_at, r.via, r.updated_at,
    c.seq,
    v.version, v.title, v.priority, v.automated,
    COALESCE(u.name, '') AS assignee_name,
    COALESCE(e.name, '') AS executed_by_name
FROM execution_results r
JOIN test_cases c ON c.id = r.case_id
JOIN case_versions v ON v.id = r.version_id
LEFT JOIN users u ON u.id = r.assignee_id
LEFT JOIN users e ON e.id = r.executed_by
WHERE r.execution_id = ?
ORDER BY r.position, c.seq;

-- name: CountResultsByStatus :many
SELECT status, COUNT(*) AS total
FROM execution_results
WHERE execution_id = ?
GROUP BY status;

-- name: DeleteStepResults :exec
DELETE FROM execution_step_results WHERE result_id = ?;

-- name: CreateStepResult :exec
INSERT INTO execution_step_results (result_id, position, status) VALUES (?, ?, ?);

-- name: ListStepResults :many
SELECT position, status FROM execution_step_results WHERE result_id = ? ORDER BY position;

-- name: CreateAttachment :one
INSERT INTO attachments (owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = ?;

-- name: ListAttachments :many
SELECT * FROM attachments WHERE owner_type = ? AND owner_id = ? ORDER BY created_at;

-- name: DeleteAttachment :exec
DELETE FROM attachments WHERE id = ?;
