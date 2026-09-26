-- name: CreateAPIToken :one
INSERT INTO api_tokens (user_id, name, token_hash, prefix, created_at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: GetAPITokenByHash :one
SELECT * FROM api_tokens WHERE token_hash = ? AND revoked_at IS NULL;

-- name: GetAPIToken :one
SELECT * FROM api_tokens WHERE id = ?;

-- name: ListAPITokens :many
SELECT * FROM api_tokens WHERE user_id = ? ORDER BY created_at DESC;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ? WHERE id = ?;

-- name: RevokeAPIToken :exec
UPDATE api_tokens SET revoked_at = ? WHERE id = ?;

-- name: GetWebhook :one
SELECT * FROM webhooks WHERE id = ?;

-- name: ListWebhooks :many
SELECT * FROM webhooks WHERE project_id = ? ORDER BY created_at;

-- name: ListActiveWebhooks :many
SELECT * FROM webhooks WHERE project_id = ? AND active = 1;

-- name: CreateWebhook :one
INSERT INTO webhooks (project_id, url, secret, events, active, created_at, updated_at)
VALUES (?, ?, ?, ?, 1, ?, ?)
RETURNING *;

-- name: UpdateWebhook :one
UPDATE webhooks SET url = ?, secret = ?, events = ?, active = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteWebhook :exec
DELETE FROM webhooks WHERE id = ?;

-- name: RecordWebhookDelivery :exec
UPDATE webhooks SET last_status = ?, last_error = ?, last_sent_at = ? WHERE id = ?;
