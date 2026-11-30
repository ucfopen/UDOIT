package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"rewritetest/internal/lms/internal/record"
	lmssqlc "rewritetest/internal/lms/internal/storage/mysql/sqlc"
)

func (r *Store) SyncHierarchy(ctx context.Context, courseID int64, nodes []record.HierarchyNode, memberships []record.ResourceMembership) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	queries := r.queries.WithTx(tx)

	if err := queries.DeleteResourceMembershipsByCourseID(ctx, uint64(courseID)); err != nil {
		return err
	}
	if err := queries.DeleteHierarchyNodesByCourseID(ctx, uint64(courseID)); err != nil {
		return err
	}

	orderedNodes, err := hierarchyNodesParentFirst(nodes)
	if err != nil {
		return err
	}
	for _, node := range orderedNodes {
		externalData, err := marshalHierarchyData(node.ExternalData)
		if err != nil {
			return err
		}
		if err := queries.InsertHierarchyNode(ctx, lmssqlc.InsertHierarchyNodeParams{
			CourseID: uint64(courseID), ExternalID: node.ExternalID,
			ParentExternalID: sql.NullString{String: node.ParentExternalID, Valid: node.ParentExternalID != ""},
			NodeKind:         node.Kind, Title: node.Title, Position: node.Position, ExternalData: externalData,
		}); err != nil {
			return err
		}
	}
	for _, membership := range memberships {
		externalData, err := marshalHierarchyData(membership.ExternalData)
		if err != nil {
			return err
		}
		if err := queries.InsertResourceMembership(ctx, lmssqlc.InsertResourceMembershipParams{
			CourseID: uint64(courseID), ExternalID: membership.ExternalID,
			HierarchyExternalID: membership.HierarchyExternalID,
			ResourceKind:        membership.ResourceKind, ResourceExternalID: membership.ResourceExternalID,
			Position: membership.Position, ExternalData: externalData,
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func hierarchyNodesParentFirst(nodes []record.HierarchyNode) ([]record.HierarchyNode, error) {
	byExternalID := make(map[string]record.HierarchyNode, len(nodes))
	for _, node := range nodes {
		if node.ExternalID == "" {
			return nil, fmt.Errorf("hierarchy node external ID is required")
		}
		if _, exists := byExternalID[node.ExternalID]; exists {
			return nil, fmt.Errorf("duplicate hierarchy node external ID %q", node.ExternalID)
		}
		byExternalID[node.ExternalID] = node
	}

	ordered := make([]record.HierarchyNode, 0, len(nodes))
	inserted := make(map[string]struct{}, len(nodes))
	for len(ordered) < len(nodes) {
		progress := false
		for _, node := range nodes {
			if _, exists := inserted[node.ExternalID]; exists {
				continue
			}
			if node.ParentExternalID != "" {
				if _, parentIncluded := byExternalID[node.ParentExternalID]; !parentIncluded {
					return nil, fmt.Errorf("hierarchy node %q references missing parent %q", node.ExternalID, node.ParentExternalID)
				}
				if _, parentInserted := inserted[node.ParentExternalID]; !parentInserted {
					continue
				}
			}
			ordered = append(ordered, node)
			inserted[node.ExternalID] = struct{}{}
			progress = true
		}
		if !progress {
			return nil, fmt.Errorf("hierarchy nodes contain a parent cycle")
		}
	}
	return ordered, nil
}

func marshalHierarchyData(data map[string]any) (json.RawMessage, error) {
	if data == nil {
		data = map[string]any{}
	}
	return json.Marshal(data)
}

var _ interface {
	SyncHierarchy(context.Context, int64, []record.HierarchyNode, []record.ResourceMembership) error
} = (*Store)(nil)
