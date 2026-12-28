-- name: ListSuites :many
SELECT * FROM suites WHERE project_id = ? ORDER BY position, name COLLATE NOCASE;

-- name: GetSuite :one
SELECT * FROM suites WHERE id = ?;

-- name: CreateSuite :one
INSERT INTO suites (project_id, parent_id, name, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: RenameSuite :exec
UPDATE suites SET name = ?, updated_at = ? WHERE id = ?;

-- name: MoveSuite :exec
UPDATE suites SET parent_id = ?, position = ?, updated_at = ? WHERE id = ?;

-- name: DeleteSuite :exec
DELETE FROM suites WHERE id = ?;

-- name: NextSuitePosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM suites
WHERE project_id = ? AND parent_id IS sqlc.narg(parent_id);

-- name: CountSubSuites :one
SELECT COUNT(*) FROM suites WHERE parent_id = ?;

-- name: CountCasesInSuite :one
-- Conta também os arquivados: excluir a suíte os apagaria em cascata, junto com
-- os resultados que eles já têm.
SELECT COUNT(*) FROM test_cases WHERE suite_id = ?;
