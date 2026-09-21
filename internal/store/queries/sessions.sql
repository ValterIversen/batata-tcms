-- name: CreateSession :exec
INSERT INTO sessions (id, user_id, created_at, expires_at, ip, user_agent)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetSessionUser :one
SELECT u.*, s.expires_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = ? AND s.expires_at > ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = ?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: RecordLoginAttempt :exec
INSERT INTO login_attempts (email, ip, at) VALUES (?, ?, ?);

-- name: CountRecentLoginAttempts :one
SELECT COUNT(*) FROM login_attempts
WHERE lower(email) = lower(?) AND at > ?;

-- name: ClearLoginAttempts :exec
DELETE FROM login_attempts WHERE lower(email) = lower(?);

-- name: DeleteOldLoginAttempts :exec
DELETE FROM login_attempts WHERE at <= ?;
