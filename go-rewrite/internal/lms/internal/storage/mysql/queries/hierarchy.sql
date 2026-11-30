-- name: DeleteResourceMembershipsByCourseID :exec
DELETE FROM lms_resource_membership
WHERE course_id = sqlc.arg(course_id);

-- name: DeleteHierarchyNodesByCourseID :exec
DELETE FROM lms_hierarchy_node
WHERE course_id = sqlc.arg(course_id);

-- name: InsertHierarchyNode :exec
INSERT INTO lms_hierarchy_node (
  course_id, external_id, parent_external_id, node_kind, title, position, external_data
)
VALUES (
  sqlc.arg(course_id), sqlc.arg(external_id), sqlc.arg(parent_external_id), sqlc.arg(node_kind),
  sqlc.arg(title), sqlc.arg(position), sqlc.arg(external_data)
);

-- name: InsertResourceMembership :exec
INSERT INTO lms_resource_membership (
  course_id, external_id, hierarchy_external_id, resource_kind, resource_external_id, position, external_data
)
VALUES (
  sqlc.arg(course_id), sqlc.arg(external_id), sqlc.arg(hierarchy_external_id), sqlc.arg(resource_kind),
  sqlc.arg(resource_external_id), sqlc.arg(position), sqlc.arg(external_data)
);
