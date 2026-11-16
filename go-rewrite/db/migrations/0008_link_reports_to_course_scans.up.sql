ALTER TABLE report
    ADD COLUMN course_scan_id BIGINT UNSIGNED NULL,
    ADD UNIQUE KEY uniq_report_course_scan_id (course_scan_id),
    ADD CONSTRAINT fk_report_course_scan_id
        FOREIGN KEY (course_scan_id) REFERENCES course_scan (id)
        ON DELETE SET NULL;
