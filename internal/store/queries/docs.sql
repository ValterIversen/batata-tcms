-- name: CreateDocPage :one
INSERT INTO doc_pages (project_id, parent_id, title, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: NextDocPosition :one
SELECT COALESCE(MAX(position), -1) + 1 FROM doc_pages
WHERE project_id = ? AND parent_id IS sqlc.narg(parent_id);

-- name: PublishDocPage :exec
UPDATE doc_pages
SET title = ?, body = ?, version = ?, reviewed_at = ?, reviewed_by = ?, updated_at = ?
WHERE id = ?;

-- name: PlaceDocPage :exec
UPDATE doc_pages SET parent_id = ?, position = ? WHERE id = ?;

-- name: ReviewDocPage :exec
UPDATE doc_pages SET reviewed_at = ?, reviewed_by = ? WHERE id = ?;

-- name: DeleteDocPage :exec
DELETE FROM doc_pages WHERE id = ?;

-- name: DeleteDocTags :exec
DELETE FROM doc_tags WHERE page_id = ?;

-- name: CreateDocTag :exec
INSERT INTO doc_tags (page_id, tag) VALUES (?, ?);

-- name: CreateDocVersion :exec
INSERT INTO doc_versions (page_id, number, base, title, body, tags, note, behavior, system_version, author_id, via, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ApproveDocVersion :exec
UPDATE doc_versions SET number = ?, approved_by = ?, created_at = ? WHERE id = ?;

-- name: DeleteDocProposal :exec
DELETE FROM doc_versions WHERE page_id = ? AND number IS NULL;
