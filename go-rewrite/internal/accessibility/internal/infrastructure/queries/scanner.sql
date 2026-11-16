-- name: CreateReport :execresult
INSERT INTO report (course_id, course_scan_id, error_count, suggestion_count, file_count, scanned_by, content_fixed, content_resolved)
VALUES (
  sqlc.arg(course_id),
  sqlc.arg(course_scan_id),
  sqlc.arg(error_count),
  sqlc.arg(suggestion_count),
  sqlc.arg(file_count),
  sqlc.arg(scanned_by),
  sqlc.arg(content_fixed),
  sqlc.arg(content_resolved)
 );

-- name: GetReportByID :one
SELECT id, course_id, course_scan_id, error_count, suggestion_count, file_count, scanned_by, content_fixed, content_resolved, created_at, updated_at
FROM report
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetLatestCompletedReportByCourseID :one
SELECT r.id, r.course_id, r.course_scan_id, r.error_count, r.suggestion_count, r.file_count, r.scanned_by, r.content_fixed, r.content_resolved, r.created_at, r.updated_at
FROM report r
JOIN course_scan cs ON cs.id = r.course_scan_id
WHERE r.course_id = sqlc.arg(course_id)
  AND cs.completed_at IS NOT NULL
ORDER BY cs.completed_at DESC, r.id DESC
LIMIT 1;

-- name: GetCourseScanByID :one
SELECT id, course_id, scanned_by, started_at, completed_at
FROM course_scan
WHERE id = sqlc.arg(id)
LIMIT 1;

-- name: GetLastCompletedCourseScan :one
SELECT completed_at
FROM course_scan
WHERE course_id = sqlc.arg(course_id)
  AND completed_at IS NOT NULL
ORDER BY completed_at DESC
LIMIT 1;

-- name: CreateCourseScan :execresult
INSERT INTO course_scan (course_id, scanned_by, started_at)
VALUES (
  sqlc.arg(course_id),
  sqlc.arg(scanned_by),
  sqlc.arg(started_at)
);

-- name: CompleteCourseScan :exec
UPDATE course_scan
SET completed_at = sqlc.arg(completed_at)
WHERE id = sqlc.arg(id);
