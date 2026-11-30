ALTER TABLE file_item
ADD COLUMN replaces_file_id BIGINT UNSIGNED NULL,
ADD KEY idx_file_item_replaces_file_id (replaces_file_id),
ADD CONSTRAINT fk_file_item_replaces_file_id
  FOREIGN KEY (replaces_file_id) REFERENCES file_item (id)
  ON DELETE SET NULL;
