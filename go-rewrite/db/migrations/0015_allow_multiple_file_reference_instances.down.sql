DELETE duplicate_reference
FROM accessibility_file_reference duplicate_reference
JOIN accessibility_file_reference retained_reference
  ON retained_reference.content_item_id = duplicate_reference.content_item_id
  AND retained_reference.file_id = duplicate_reference.file_id
  AND retained_reference.id < duplicate_reference.id;

ALTER TABLE accessibility_file_reference
  DROP INDEX idx_accessibility_file_reference_content_file,
  DROP INDEX idx_accessibility_file_reference_file_id,
  ADD CONSTRAINT uniq_accessibility_file_reference_content_file UNIQUE (content_item_id, file_id);
