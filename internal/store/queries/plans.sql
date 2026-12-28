-- name: GetTestPlan :one
SELECT * FROM test_plans WHERE id = ?;

-- name: ListTestPlans :many
SELECT * FROM test_plans WHERE project_id = ? ORDER BY name COLLATE NOCASE;

-- name: ListActiveTestPlans :many
SELECT * FROM test_plans WHERE project_id = ? AND active = 1 ORDER BY name COLLATE NOCASE;

-- name: CreateTestPlan :one
INSERT INTO test_plans (project_id, name, description, active, created_by, created_at, updated_at)
VALUES (?, ?, ?, 1, ?, ?, ?)
RETURNING *;

-- name: UpdateTestPlan :one
UPDATE test_plans SET name = ?, description = ?, active = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteTestPlan :exec
DELETE FROM test_plans WHERE id = ?;

-- name: CountPlanItems :one
SELECT COUNT(*) FROM test_plan_items WHERE plan_id = ?;

-- name: NextPlanItemPosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM test_plan_items WHERE plan_id = ?;

-- name: AddPlanItem :exec
INSERT INTO test_plan_items (plan_id, case_id, version_id, position)
VALUES (?, ?, ?, ?)
ON CONFLICT (plan_id, case_id) DO UPDATE SET version_id = excluded.version_id;

-- name: RemovePlanItem :exec
DELETE FROM test_plan_items WHERE plan_id = ? AND case_id = ?;

-- name: ListPlanItems :many
SELECT
    i.plan_id, i.case_id, i.version_id, i.position,
    c.seq, c.suite_id, c.archived_at,
    v.version, v.status, v.title, v.priority, v.automated,
    COALESCE(t.name, '') AS type_name,
    (SELECT MAX(version) FROM case_versions WHERE case_id = c.id AND status = 'ready') AS latest_ready
FROM test_plan_items i
JOIN test_cases c ON c.id = i.case_id
JOIN case_versions v ON v.id = i.version_id
LEFT JOIN case_types t ON t.id = v.type_id
WHERE i.plan_id = ?
ORDER BY i.position, c.seq;
