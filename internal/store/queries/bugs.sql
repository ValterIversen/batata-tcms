-- name: GetBug :one
SELECT * FROM bugs WHERE id = ?;

-- name: NextBugSeq :one
SELECT COALESCE(MAX(seq), 0) + 1 FROM bugs WHERE project_id = ?;

-- name: CreateBug :one
INSERT INTO bugs (
    project_id, seq, title, description, steps, actual, expected,
    severity, status, environment, external_link,
    case_id, execution_id, reporter_id, assignee_id,
    found_version, fixed_version, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateBug :one
UPDATE bugs SET
    title = ?,
    description = ?,
    steps = ?,
    actual = ?,
    expected = ?,
    severity = ?,
    status = ?,
    environment = ?,
    external_link = ?,
    assignee_id = ?,
    found_version = ?,
    fixed_version = ?,
    updated_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteBug :exec
DELETE FROM bugs WHERE id = ?;

-- name: ListBugsByExecution :many
SELECT
    b.*,
    COALESCE(r.name, '') AS reporter_name,
    COALESCE(a.name, '') AS assignee_name,
    COALESCE(c.seq, 0) AS case_seq
FROM bugs b
LEFT JOIN users r ON r.id = b.reporter_id
LEFT JOIN users a ON a.id = b.assignee_id
LEFT JOIN test_cases c ON c.id = b.case_id
WHERE b.execution_id = ?
ORDER BY
    CASE b.severity
        WHEN 'critical' THEN 0
        WHEN 'high' THEN 1
        WHEN 'medium' THEN 2
        ELSE 3
    END,
    b.seq;

-- name: CountBugsByExecution :one
SELECT COUNT(*) FROM bugs WHERE execution_id = ?;

-- name: ListBugTags :many
SELECT tag FROM bug_tags WHERE bug_id = ? ORDER BY tag;

-- name: CreateBugTag :exec
INSERT INTO bug_tags (bug_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteBugTags :exec
DELETE FROM bug_tags WHERE bug_id = ?;

-- name: CreateBugEvent :exec
INSERT INTO bug_events (bug_id, user_id, from_status, to_status, note, via, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ListBugEvents :many
SELECT e.*, COALESCE(u.name, '') AS user_name
FROM bug_events e
LEFT JOIN users u ON u.id = e.user_id
WHERE e.bug_id = ?
ORDER BY e.id DESC;
