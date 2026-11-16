ALTER TABLE report
    DROP COLUMN scanner_version,
    DROP COLUMN files_pending_review,
    DROP COLUMN files_reviewed,
    DROP COLUMN files_total,
    DROP COLUMN scan_rules,
    DROP COLUMN items_scanned;
