CREATE TABLE lms_hierarchy_node (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  course_id BIGINT UNSIGNED NOT NULL,
  external_id VARCHAR(255) NOT NULL,
  parent_external_id VARCHAR(255) DEFAULT NULL,
  node_kind VARCHAR(64) NOT NULL,
  title VARCHAR(255) NOT NULL,
  position BIGINT NOT NULL DEFAULT 0,
  external_data JSON NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uniq_lms_hierarchy_node_course_external (course_id, external_id),
  KEY idx_lms_hierarchy_node_parent (course_id, parent_external_id),
  CONSTRAINT fk_lms_hierarchy_node_course
    FOREIGN KEY (course_id) REFERENCES course (id)
    ON DELETE CASCADE,
  CONSTRAINT fk_lms_hierarchy_node_parent
    FOREIGN KEY (course_id, parent_external_id)
    REFERENCES lms_hierarchy_node (course_id, external_id)
    ON DELETE CASCADE
);

CREATE TABLE lms_resource_membership (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  course_id BIGINT UNSIGNED NOT NULL,
  external_id VARCHAR(255) NOT NULL,
  hierarchy_external_id VARCHAR(255) NOT NULL,
  resource_kind VARCHAR(64) NOT NULL,
  resource_external_id VARCHAR(255) NOT NULL,
  position BIGINT NOT NULL DEFAULT 0,
  external_data JSON NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uniq_lms_resource_membership_course_external (course_id, external_id),
  KEY idx_lms_resource_membership_node (course_id, hierarchy_external_id),
  KEY idx_lms_resource_membership_resource (course_id, resource_kind, resource_external_id),
  CONSTRAINT fk_lms_resource_membership_node
    FOREIGN KEY (course_id, hierarchy_external_id)
    REFERENCES lms_hierarchy_node (course_id, external_id)
    ON DELETE CASCADE,
  CONSTRAINT fk_lms_resource_membership_course
    FOREIGN KEY (course_id) REFERENCES course (id)
    ON DELETE CASCADE
);
