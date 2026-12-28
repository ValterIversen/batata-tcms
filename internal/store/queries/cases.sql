-- name: ListCaseTypes :many
SELECT * FROM case_types ORDER BY name COLLATE NOCASE;

-- name: ListActiveCaseTypes :many
SELECT * FROM case_types WHERE active = 1 ORDER BY name COLLATE NOCASE;

-- name: GetCaseType :one
SELECT * FROM case_types WHERE id = ?;

-- name: CreateCaseType :one
INSERT INTO case_types (name, active, created_at, updated_at)
VALUES (?, 1, ?, ?)
RETURNING *;

-- name: UpdateCaseType :one
UPDATE case_types SET name = ?, active = ?, updated_at = ? WHERE id = ?
RETURNING *;

-- name: GetTestCase :one
SELECT * FROM test_cases WHERE id = ?;

-- name: NextCaseSeq :one
SELECT COALESCE(MAX(seq), 0) + 1 FROM test_cases WHERE project_id = ?;

-- name: NextCasePosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM test_cases WHERE suite_id = ?;

-- name: CreateTestCase :one
INSERT INTO test_cases (project_id, suite_id, seq, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: MoveTestCase :exec
UPDATE test_cases SET suite_id = ?, position = ?, updated_at = ? WHERE id = ?;

-- name: SetTestCaseArchived :exec
UPDATE test_cases SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: TouchTestCase :exec
UPDATE test_cases SET updated_at = ? WHERE id = ?;

-- name: DeleteTestCase :exec
DELETE FROM test_cases WHERE id = ?;

-- name: CreateCaseVersion :one
INSERT INTO case_versions (
    case_id, version, status, title, description, preconditions, test_data,
    priority, type_id, automated, created_by, via, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateCaseVersion :one
UPDATE case_versions SET
    title = ?,
    description = ?,
    preconditions = ?,
    test_data = ?,
    priority = ?,
    type_id = ?,
    automated = ?,
    updated_at = ?
WHERE id = ?
RETURNING *;

-- name: SetCaseVersionStatus :exec
UPDATE case_versions SET status = ?, updated_at = ? WHERE id = ?;

-- name: CheckCaseVersionDocs :exec
UPDATE case_versions SET docs_checked_at = ? WHERE id = ?;

-- name: GetCaseVersion :one
SELECT * FROM case_versions WHERE id = ?;

-- name: ListCaseVersions :many
SELECT * FROM case_versions WHERE case_id = ? ORDER BY version DESC;

-- name: NextCaseVersionNumber :one
SELECT COALESCE(MAX(version), 0) + 1 FROM case_versions WHERE case_id = ?;

-- name: LatestCaseVersion :one
SELECT * FROM case_versions WHERE case_id = ? ORDER BY version DESC LIMIT 1;

-- name: LatestReadyCaseVersion :one
SELECT * FROM case_versions WHERE case_id = ? AND status = 'ready'
ORDER BY version DESC LIMIT 1;

-- name: DraftCaseVersion :one
SELECT * FROM case_versions WHERE case_id = ? AND status = 'draft'
ORDER BY version DESC LIMIT 1;

-- name: CreateCaseStep :exec
INSERT INTO case_steps (version_id, position, action, expected) VALUES (?, ?, ?, ?);

-- name: ListCaseSteps :many
SELECT * FROM case_steps WHERE version_id = ? ORDER BY position;

-- name: DeleteCaseSteps :exec
DELETE FROM case_steps WHERE version_id = ?;

-- name: CreateCaseTag :exec
INSERT INTO case_tags (version_id, tag) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: ListCaseTags :many
SELECT tag FROM case_tags WHERE version_id = ? ORDER BY tag;

-- name: DeleteCaseTags :exec
DELETE FROM case_tags WHERE version_id = ?;

-- name: ListProjectTags :many
-- Parte do registro e confere, tag por tag, se algum caso a usa: varrer todas
-- as tags dos casos ficava caro em projetos grandes. O CROSS JOIN fixa a ordem
-- da tag para o caso; sem ele, uma tag sem uso podia percorrer o projeto todo.
SELECT g.name
FROM tags g
WHERE g.project_id = ?1 AND EXISTS (
    SELECT 1
    FROM case_tags t
    CROSS JOIN case_versions v ON v.id = t.version_id
    CROSS JOIN test_cases c ON c.id = v.case_id
    WHERE t.tag = g.name AND c.project_id = ?1
)
ORDER BY g.name;

-- name: ListProjectBugTags :many
SELECT g.name
FROM tags g
WHERE g.project_id = ?1 AND EXISTS (
    SELECT 1
    FROM bug_tags t
    CROSS JOIN bugs b ON b.id = t.bug_id
    WHERE t.tag = g.name AND b.project_id = ?1
)
ORDER BY g.name;

-- name: ListTags :many
SELECT name FROM tags WHERE project_id = ? ORDER BY name;

-- name: CountCaseResults :one
SELECT COUNT(*) FROM execution_results WHERE case_id = ?;
