ALTER TABLE file_item
ADD COLUMN replaces_file_id BIGINT UNSIGNED NULL,
ADD KEY idx_file_item_replaces_file_id (replaces_file_id),
ADD CONSTRAINT fk_file_item_replaces_file_id
  FOREIGN KEY (replaces_file_id) REFERENCES file_item (id)
  ON DELETE SET NULL;

UPDATE file_item replacement_file
JOIN file_issue fi ON fi.replacement_file_id = replacement_file.id
SET replacement_file.replaces_file_id = fi.file_id;

ALTER TABLE file_issue
DROP FOREIGN KEY fk_file_issue_replacement_file_id,
DROP INDEX uniq_file_issue_replacement_file_id,
DROP COLUMN replacement_file_id;
