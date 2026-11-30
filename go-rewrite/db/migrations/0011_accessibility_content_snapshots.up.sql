ALTER TABLE content_item
    DROP COLUMN content_hash,
    DROP COLUMN content_changed_at;

CREATE TABLE content_scan_snapshot (
    content_item_id BIGINT UNSIGNED NOT NULL,
    content_hash CHAR(64) NOT NULL,
    provider_snapshot JSON NOT NULL,
    last_scanned_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (content_item_id),
    CONSTRAINT fk_content_scan_snapshot_content_item_id
        FOREIGN KEY (content_item_id) REFERENCES content_item (id)
        ON DELETE CASCADE
);
