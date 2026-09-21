-- name: GetMemberRole :one
SELECT role FROM project_members WHERE project_id = ? AND user_id = ?;

-- name: ListProjectMembers :many
SELECT m.project_id, m.user_id, m.role, m.created_at,
       u.name AS user_name, u.email AS user_email, u.active AS user_active
FROM project_members m
JOIN users u ON u.id = m.user_id
WHERE m.project_id = ?
ORDER BY u.name COLLATE NOCASE;

-- name: SetProjectMember :exec
INSERT INTO project_members (project_id, user_id, role, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role;

-- name: RemoveProjectMember :exec
DELETE FROM project_members WHERE project_id = ? AND user_id = ?;

-- name: CountProjectAdmins :one
SELECT COUNT(*) FROM project_members WHERE project_id = ? AND role = 'admin';
