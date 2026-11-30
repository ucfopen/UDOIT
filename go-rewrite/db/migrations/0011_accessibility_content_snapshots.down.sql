DROP TABLE content_scan_snapshot;

ALTER TABLE content_item
    ADD COLUMN content_hash VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN content_changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6);
