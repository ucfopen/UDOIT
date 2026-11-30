CREATE TABLE accessibility_file_reference (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  content_item_id BIGINT UNSIGNED NOT NULL,
  file_id BIGINT UNSIGNED NOT NULL,
  xpath TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  CONSTRAINT uniq_accessibility_file_reference_content_file UNIQUE (content_item_id, file_id),
  CONSTRAINT fk_accessibility_file_reference_content
    FOREIGN KEY (content_item_id) REFERENCES content_item(id)
    ON DELETE CASCADE,
  CONSTRAINT fk_accessibility_file_reference_file
    FOREIGN KEY (file_id) REFERENCES file_item(id)
    ON DELETE CASCADE
);

INSERT INTO accessibility_file_reference (content_item_id, file_id, xpath, created_at, updated_at)
SELECT content_item_id, file_id, '', created_at, updated_at FROM file_reference;

DROP TABLE file_reference;
