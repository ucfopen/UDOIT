ALTER TABLE file_item
DROP FOREIGN KEY fk_file_item_replaces_file_id,
DROP INDEX idx_file_item_replaces_file_id,
DROP COLUMN replaces_file_id;
