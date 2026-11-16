ALTER TABLE report
    DROP FOREIGN KEY fk_report_course_scan_id,
    DROP INDEX uniq_report_course_scan_id,
    DROP COLUMN course_scan_id;
