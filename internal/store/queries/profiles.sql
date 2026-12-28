-- name: ListProfiles :many
SELECT p.*, (SELECT COUNT(DISTINCT m.user_id) FROM project_members m WHERE m.profile_id = p.id) AS people
FROM profiles p
ORDER BY p.name COLLATE NOCASE;

-- name: GetProfile :one
SELECT p.*, (SELECT COUNT(DISTINCT m.user_id) FROM project_members m WHERE m.profile_id = p.id) AS people
FROM profiles p
WHERE p.id = ?;

-- name: CreateProfile :one
INSERT INTO profiles (name, permissions, created_at, updated_at)
VALUES (?, ?, ?, ?)
RETURNING *;

-- name: UpdateProfile :exec
UPDATE profiles SET name = ?, permissions = ?, updated_at = ? WHERE id = ?;

-- name: DeleteProfile :exec
DELETE FROM profiles WHERE id = ?;
