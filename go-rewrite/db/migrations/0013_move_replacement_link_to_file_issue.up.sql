ALTER TABLE file_issue
ADD COLUMN replacement_file_id BIGINT UNSIGNED NULL,
ADD UNIQUE KEY uniq_file_issue_replacement_file_id (replacement_file_id),
ADD CONSTRAINT fk_file_issue_replacement_file_id
  FOREIGN KEY (replacement_file_id) REFERENCES file_item (id)
  ON DELETE SET NULL;

UPDATE file_issue fi
JOIN file_item original_file ON original_file.id = fi.file_id
JOIN file_item replacement_file ON replacement_file.replaces_file_id = original_file.id
SET fi.replacement_file_id = replacement_file.id
WHERE original_file.is_replacement = 0;

ALTER TABLE file_item
DROP FOREIGN KEY fk_file_item_replaces_file_id,
DROP INDEX idx_file_item_replaces_file_id,
DROP COLUMN replaces_file_id;
