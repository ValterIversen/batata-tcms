-- name: GetUser :one
SELECT * FROM users WHERE id = ?;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(?);

-- name: ListUsers :many
SELECT * FROM users ORDER BY name COLLATE NOCASE;

-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: CreateUser :one
INSERT INTO users (
    email, name, password_hash, is_root, must_change_password,
    locale, theme, active, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
RETURNING *;

-- name: UpdateUser :one
UPDATE users SET
    name = ?,
    email = ?,
    locale = ?,
    theme = ?,
    updated_at = ?
WHERE id = ?
RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users SET
    password_hash = ?,
    must_change_password = ?,
    updated_at = ?
WHERE id = ?;

-- name: SetUserTwoFactor :exec
UPDATE users SET two_factor = ?, updated_at = ? WHERE id = ?;

-- name: SetUserActive :exec
UPDATE users SET active = ?, updated_at = ? WHERE id = ?;

-- name: DeleteUser :exec
DELETE FROM users WHERE id = ? AND is_root = 0;
