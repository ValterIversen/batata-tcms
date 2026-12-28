-- name: ListTestAccounts :many
SELECT a.*, (
    SELECT COUNT(DISTINCT v.case_id)
    FROM case_accounts ca
    JOIN case_versions v ON v.id = ca.version_id
    WHERE ca.account_id = a.id
) AS case_count
FROM test_accounts a
WHERE a.project_id = ?
ORDER BY a.name COLLATE NOCASE;

-- name: GetTestAccount :one
SELECT * FROM test_accounts WHERE id = ?;

-- name: CreateTestAccount :one
INSERT INTO test_accounts (project_id, name, login, password, environment, notes, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateTestAccount :one
UPDATE test_accounts SET name = ?, login = ?, password = ?, environment = ?, notes = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteTestAccount :exec
DELETE FROM test_accounts WHERE id = ?;

-- name: ListCaseAccounts :many
SELECT a.*
FROM case_accounts ca
JOIN test_accounts a ON a.id = ca.account_id
WHERE ca.version_id = ?
ORDER BY a.name COLLATE NOCASE;

-- name: AddCaseAccount :exec
INSERT INTO case_accounts (version_id, account_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: DeleteCaseAccounts :exec
DELETE FROM case_accounts WHERE version_id = ?;
