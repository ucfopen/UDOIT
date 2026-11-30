package lms

import (
	"context"

	"rewritetest/internal/lms/internal/record"
	"rewritetest/internal/shared/auth"
)

func (m *Service) SynchronizeCourse(ctx context.Context, principal auth.Principal, courseID int64, snapshots map[int64]map[string]any) (CourseSynchronization, error) {
	course, err := m.GetCourse(ctx, courseID)
	if err != nil {
		return CourseSynchronization{}, err
	}
	currentContentItems, err := m.contentByCourse(ctx, courseID)
	if err != nil {
		return CourseSynchronization{}, err
	}
	currentByExternalID := make(map[string]ContentItem, len(currentContentItems))
	existing := make([]ExistingContentItem, len(currentContentItems))
	for i, item := range currentContentItems {
		currentByExternalID[item.ExternalID] = item
		existing[i] = ExistingContentItem{ID: item.ID, ExternalID: item.ExternalID, ExternalData: item.ExternalData, Snapshot: snapshots[item.ID]}
	}
	externalContent, err := m.GetCourseContent(ctx, GetCourseContentRequest{
		CourseID: courseID, ExternalCourseID: course.ExternalID, ExternalCourseData: course.ExternalData,
		TenantID: principal.TenantID, UserID: principal.AgentID, CurrentContent: existing,
	})
	if err != nil {
		return CourseSynchronization{}, err
	}
	externalContentIDs := make(map[string]struct{}, len(externalContent.ContentItems))
	for _, item := range externalContent.ContentItems {
		externalContentIDs[item.ExternalID] = struct{}{}
	}
	removedContentIDs := make([]int64, 0)
	for _, item := range currentContentItems {
		if _, exists := externalContentIDs[item.ExternalID]; !exists {
			removedContentIDs = append(removedContentIDs, item.ID)
		}
	}
	contents := make([]ScannableContent, 0, len(externalContent.ContentItems))
	contentToPersist := make([]ContentItem, 0, len(externalContent.ContentItems))
	for _, item := range externalContent.ContentItems {
		current := currentByExternalID[item.ExternalID]
		contentToPersist = append(contentToPersist, ContentItem{
			ID: current.ID, CourseID: courseID, ExternalID: item.ExternalID, ExternalData: item.ExternalData,
		})
		contents = append(contents, ScannableContent{
			ID: current.ID, CourseID: courseID, ExternalID: item.ExternalID, ExternalData: item.ExternalData,
			HTML: item.HTML, HTMLFetched: item.HTMLFetched, Snapshot: item.Snapshot,
		})
	}
	if len(contentToPersist) > 0 {
		persistedContent, err := m.upsertContentItems(ctx, contentToPersist)
		if err != nil {
			return CourseSynchronization{}, err
		}
		idMap := make(map[string]int64, len(persistedContent))
		for _, item := range persistedContent {
			idMap[item.ExternalID] = item.ID
		}
		for i := range contents {
			if id, ok := idMap[contents[i].ExternalID]; ok {
				contents[i].ID = id
			}
		}
	}
	if len(removedContentIDs) > 0 {
		// Deleting content_item rows relies on the shared database's ON DELETE CASCADE
		// to remove linked HTML issues and accessibility file references.
		if err := m.store.DeleteContentByIDs(ctx, removedContentIDs); err != nil {
			return CourseSynchronization{}, err
		}
	}
	filesToSync := make([]FileSyncInput, len(externalContent.Files))
	for i, file := range externalContent.Files {
		filesToSync[i] = FileSyncInput{
			FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt,
			FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID,
			ExternalData: file.ExternalData,
		}
	}
	if err := m.SyncFilesForCourse(ctx, courseID, filesToSync); err != nil {
		return CourseSynchronization{}, err
	}
	hierarchyNodes := make([]record.HierarchyNode, len(externalContent.HierarchyNodes))
	for i, node := range externalContent.HierarchyNodes {
		hierarchyNodes[i] = record.HierarchyNode{
			CourseID: courseID, ExternalID: node.ExternalID, ParentExternalID: node.ParentExternalID,
			Kind: node.Kind, Title: node.Title, Position: node.Position, ExternalData: node.ExternalData,
		}
	}
	resourceMemberships := make([]record.ResourceMembership, len(externalContent.ResourceMemberships))
	for i, membership := range externalContent.ResourceMemberships {
		resourceMemberships[i] = record.ResourceMembership{
			CourseID: courseID, ExternalID: membership.ExternalID,
			HierarchyExternalID: membership.HierarchyExternalID,
			ResourceKind:        membership.ResourceKind, ResourceExternalID: membership.ResourceExternalID,
			Position: membership.Position, ExternalData: membership.ExternalData,
		}
	}
	if err := m.store.SyncHierarchy(ctx, courseID, hierarchyNodes, resourceMemberships); err != nil {
		return CourseSynchronization{}, err
	}
	files, err := m.GetFilesByCourse(ctx, courseID)
	if err != nil {
		return CourseSynchronization{}, err
	}
	return CourseSynchronization{
		Course: course, ContentCount: len(externalContent.ContentItems), Contents: contents, Files: files,
		HierarchyNodes: externalContent.HierarchyNodes, ResourceMemberships: externalContent.ResourceMemberships,
	}, nil
}
