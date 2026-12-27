-- name: GetProject :one
SELECT * FROM projects WHERE id = ?;

-- name: GetProjectByKey :one
SELECT * FROM projects WHERE upper(key) = upper(?);

-- name: ListProjects :many
SELECT * FROM projects
WHERE (sqlc.arg(include_archived) = 1 OR archived_at IS NULL)
ORDER BY name COLLATE NOCASE;

-- name: ListProjectsForUser :many
SELECT p.*, m.profile_id, f.name AS profile_name, f.permissions
FROM projects p
JOIN project_members m ON m.project_id = p.id
JOIN profiles f ON f.id = m.profile_id
WHERE m.user_id = ?
  AND (sqlc.arg(include_archived) = 1 OR p.archived_at IS NULL)
ORDER BY p.name COLLATE NOCASE;

-- name: CreateProject :one
INSERT INTO projects (key, name, description, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateProject :one
UPDATE projects SET
    key = ?,
    name = ?,
    description = ?,
    updated_at = ?
WHERE id = ?
RETURNING *;

-- name: SetProjectArchived :exec
UPDATE projects SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = ?;
