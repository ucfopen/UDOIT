-- name: CreateReport :execresult
INSERT INTO report (course_id, course_scan_id, error_count, suggestion_count, file_count, items_scanned, scan_rules, files_total, files_reviewed, files_pending_review, scanner_version, scanned_by, content_fixed, content_resolved)
VALUES (
  sqlc.arg(course_id),
  sqlc.arg(course_scan_id),
  sqlc.arg(error_count),
  sqlc.arg(suggestion_count),
  sqlc.arg(file_count),
  sqlc.arg(items_scanned),
  sqlc.arg(scan_rules),
  sqlc.arg(files_total),
  sqlc.arg(files_reviewed),
  sqlc.arg(files_pending_review),
  sqlc.arg(scanner_version),
  sqlc.arg(scanned_by),
  sqlc.arg(content_fixed),
  sqlc.arg(content_resolved)
 );

-- name: GetReportHistoryByCourseID :many
SELECT id, course_id, course_scan_id, error_count, suggestion_count, file_count,
       items_scanned, scan_rules, files_total, files_reviewed, files_pending_review,
       scanner_version, scanned_by, content_fixed, content_resolved, created_at, updated_at
FROM report
WHERE course_id = sqlc.arg(course_id)
ORDER BY created_at DESC, id DESC;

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
