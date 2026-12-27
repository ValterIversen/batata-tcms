-- name: GetMemberProfile :one
SELECT p.*
FROM project_members m
JOIN profiles p ON p.id = m.profile_id
WHERE m.project_id = ? AND m.user_id = ?;

-- name: ListProjectMembers :many
SELECT m.user_id, m.created_at, m.profile_id, p.name AS profile_name, p.permissions,
       u.name AS user_name, u.email AS user_email, u.active AS user_active
FROM project_members m
JOIN profiles p ON p.id = m.profile_id
JOIN users u ON u.id = m.user_id
WHERE m.project_id = ?
ORDER BY u.name COLLATE NOCASE;

-- name: SetProjectMember :exec
INSERT INTO project_members (project_id, user_id, profile_id, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (project_id, user_id) DO UPDATE SET profile_id = excluded.profile_id;

-- name: RemoveProjectMember :exec
DELETE FROM project_members WHERE project_id = ? AND user_id = ?;

-- name: ListAssignees :many
SELECT u.id, u.name
FROM users u
LEFT JOIN project_members m ON m.user_id = u.id AND m.project_id = sqlc.arg(project_id)
LEFT JOIN profiles p ON p.id = m.profile_id
WHERE u.active = 1
  AND (u.is_root = 1 OR (p.id IS NOT NULL AND instr(',' || p.permissions || ',', CAST(sqlc.arg(permission) AS TEXT)) > 0))
ORDER BY u.name COLLATE NOCASE;
