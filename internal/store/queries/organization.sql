-- name: GetOrganization :one
SELECT * FROM organization WHERE id = 1;

-- name: CreateOrganization :one
INSERT INTO organization (
    id, name, logo, logo_mime,
    color_primary, color_secondary, color_accent,
    default_locale, created_at, updated_at
) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: UpdateOrganization :one
UPDATE organization SET
    name = ?,
    color_primary = ?,
    color_secondary = ?,
    color_accent = ?,
    default_locale = ?,
    updated_at = ?
WHERE id = 1
RETURNING *;

-- name: UpdateOrganizationLogo :exec
UPDATE organization SET logo = ?, logo_mime = ?, updated_at = ? WHERE id = 1;

-- name: OrganizationExists :one
SELECT COUNT(*) FROM organization WHERE id = 1;

-- name: SetRequireTwoFactor :exec
UPDATE organization SET require_two_factor = ?, updated_at = ? WHERE id = 1;

-- name: TwoFactorInUse :one
SELECT CAST(EXISTS (SELECT 1 FROM users WHERE two_factor = 1)
    OR EXISTS (SELECT 1 FROM organization WHERE require_two_factor = 1) AS INTEGER);
