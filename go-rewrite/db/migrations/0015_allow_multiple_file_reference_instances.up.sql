ALTER TABLE accessibility_file_reference
  DROP INDEX uniq_accessibility_file_reference_content_file,
  ADD KEY idx_accessibility_file_reference_content_file (content_item_id, file_id),
  ADD KEY idx_accessibility_file_reference_file_id (file_id);
