-- name: GetContentItemByID :one
SELECT id, course_id, content_hash, content_changed_at, external_id, external_data, created_at, updated_at
FROM content_item
WHERE id = sqlc.arg(id);

-- name: GetContentItemMappingByID :one
SELECT id, course_id, content_hash, external_id, external_data, created_at, updated_at
FROM content_item
WHERE id = sqlc.arg(id);

-- name: GetContentItemsByCourseID :many
SELECT id, course_id, content_hash, content_changed_at, external_id, external_data, created_at, updated_at
FROM content_item
WHERE course_id = sqlc.arg(course_id);

-- name: DeleteContentItemsByIDs :exec
DELETE FROM content_item
WHERE id IN (sqlc.slice('content_item_ids'));

-- name: CreateContentItem :execresult
INSERT INTO content_item (course_id, content_hash, content_changed_at, external_id, external_data)
VALUES (
  sqlc.arg(course_id),
  sqlc.arg(content_hash),
  sqlc.arg(content_changed_at),
  sqlc.arg(external_id),
  sqlc.arg(external_data)
)
ON DUPLICATE KEY UPDATE
  id = LAST_INSERT_ID(id),
  content_changed_at = IF(content_hash <> sqlc.arg(content_hash), sqlc.arg(content_changed_at), content_changed_at),
  content_hash = sqlc.arg(content_hash),
  external_data = sqlc.arg(external_data);

-- name: UpdateContentItem :exec
UPDATE content_item
SET content_hash = sqlc.arg(content_hash),
    content_changed_at = sqlc.arg(content_changed_at),
    external_data = sqlc.arg(external_data)
WHERE id = sqlc.arg(id);
