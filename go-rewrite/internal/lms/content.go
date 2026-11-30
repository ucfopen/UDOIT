package lms

import (
	"context"
	"time"

	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/lms/internal/record"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

type GetCourseContentRequest struct {
	CourseID           int64
	ExternalCourseID   string
	ExternalCourseData map[string]any
	TenantID           int64
	UserID             int64
	CurrentContent     []ExistingContentItem
}

type ExistingContentItem struct {
	ID           int64
	ExternalData map[string]any
	ExternalID   string
	Snapshot     map[string]any
}

type CourseInfo struct {
	ID           int64
	ExternalID   string
	ExternalData map[string]any
}

type ExternalCourseContent struct {
	ContentItems        []ExternalContentItem
	Files               []ExternalFile
	HierarchyNodes      []HierarchyNode
	ResourceMemberships []ResourceMembership
}

type HierarchyNode struct {
	ExternalID       string
	ParentExternalID string
	Kind             string
	Title            string
	Position         int64
	ExternalData     map[string]any
}

type ResourceMembership struct {
	ExternalID          string
	HierarchyExternalID string
	ResourceKind        string
	ResourceExternalID  string
	Position            int64
	ExternalData        map[string]any
}

type ExternalFile struct {
	FileName     string
	FileType     string
	UpdatedAt    time.Time
	FileSize     int64
	DownloadURL  string
	ExternalID   string
	ExternalData map[string]any
}

type ExternalContentItem struct {
	ExternalID   string
	ExternalData map[string]any
	HTML         string
	HTMLFetched  bool
	Snapshot     map[string]any
}

type RefreshedContentItem struct {
	CourseID    int64
	HTML        string
	HTMLFetched bool
	Snapshot    map[string]any
}

func (m *Service) CanReadCourseContent(ctx context.Context, principal auth.Principal, courseID int64) (bool, error) {
	course, found, err := m.store.CourseByID(ctx, courseID)
	if err != nil {
		return false, err
	}
	if !found || course.TenantID != principal.TenantID {
		return false, apperr.New(apperr.CodeNotFound, "Course not found")
	}
	lmsProvider, err := m.providerForTenant(ctx, principal.TenantID)
	if err != nil {
		return false, err
	}
	return lmsProvider.CanReadCourseContent(ctx, principal.AgentID, provider.Course{
		ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData,
	})
}

func (m *Service) GetCourseContent(ctx context.Context, req GetCourseContentRequest) (ExternalCourseContent, error) {
	lmsProvider, err := m.providerForTenant(ctx, req.TenantID)
	if err != nil {
		return ExternalCourseContent{}, err
	}
	providerContent := make([]provider.ContentItem, len(req.CurrentContent))
	for i, item := range req.CurrentContent {
		providerContent[i] = provider.ContentItem{ID: item.ID, ExternalID: item.ExternalID, ExternalData: item.ExternalData, Snapshot: item.Snapshot}
	}
	snapshot, err := lmsProvider.GetContent(ctx, req.UserID, provider.Course{ID: req.CourseID, ExternalID: req.ExternalCourseID, ExternalData: req.ExternalCourseData}, providerContent)
	if err != nil {
		return ExternalCourseContent{}, err
	}
	contentItems := make([]ExternalContentItem, len(snapshot.ContentItems))
	for i, item := range snapshot.ContentItems {
		contentItems[i] = ExternalContentItem{ExternalID: item.ExternalID, ExternalData: item.ExternalData, HTML: item.HTML, HTMLFetched: item.HTMLFetched, Snapshot: item.Snapshot}
	}
	files := make([]ExternalFile, len(snapshot.Files))
	for i, file := range snapshot.Files {
		files[i] = ExternalFile{FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt, FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID, ExternalData: file.ExternalData}
	}
	hierarchyNodes := make([]HierarchyNode, len(snapshot.HierarchyNodes))
	for i, node := range snapshot.HierarchyNodes {
		hierarchyNodes[i] = HierarchyNode{
			ExternalID: node.ExternalID, ParentExternalID: node.ParentExternalID,
			Kind: node.Kind, Title: node.Title, Position: node.Position, ExternalData: node.ExternalData,
		}
	}
	resourceMemberships := make([]ResourceMembership, len(snapshot.ResourceMemberships))
	for i, membership := range snapshot.ResourceMemberships {
		resourceMemberships[i] = ResourceMembership{
			ExternalID:          membership.ExternalID,
			HierarchyExternalID: membership.HierarchyExternalID,
			ResourceKind:        membership.ResourceKind, ResourceExternalID: membership.ResourceExternalID,
			Position: membership.Position, ExternalData: membership.ExternalData,
		}
	}
	return ExternalCourseContent{
		ContentItems: contentItems, Files: files,
		HierarchyNodes: hierarchyNodes, ResourceMemberships: resourceMemberships,
	}, nil
}

func (m *Service) UpdateContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64, html string) error {
	course, content, lmsProvider, err := m.contentProviderForPrincipal(ctx, principal, contentItemID)
	if err != nil {
		return err
	}
	return lmsProvider.UpdateContentHTML(
		ctx, principal.AgentID,
		provider.Course{ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData},
		provider.ContentItem{ID: content.ID, ExternalID: content.ExternalID, ExternalData: content.ExternalData},
		html,
	)
}

func (m *Service) GetContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64) (string, error) {
	course, content, lmsProvider, err := m.contentProviderForPrincipal(ctx, principal, contentItemID)
	if err != nil {
		return "", err
	}
	return lmsProvider.GetContentHTML(
		ctx, principal.AgentID,
		provider.Course{ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData},
		provider.ContentItem{ID: content.ID, ExternalID: content.ExternalID, ExternalData: content.ExternalData},
	)
}

// FetchContentHTML fetches one content item's current HTML from the LMS.
func (m *Service) FetchContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64, snapshotData map[string]any) (RefreshedContentItem, error) {
	course, content, lmsProvider, err := m.contentProviderForPrincipal(ctx, principal, contentItemID)
	if err != nil {
		return RefreshedContentItem{}, err
	}
	if principal.CourseID > 0 && principal.CourseID != course.ID {
		return RefreshedContentItem{}, apperr.New(apperr.CodeNotFound, "Content item not found")
	}
	canRead, err := lmsProvider.CanReadCourseContent(ctx, principal.AgentID, provider.Course{
		ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData,
	})
	if err != nil {
		return RefreshedContentItem{}, err
	}
	if !canRead {
		return RefreshedContentItem{}, apperr.Forbidden("User cannot read course content")
	}
	fetched, err := lmsProvider.FetchContentItem(
		ctx, principal.AgentID,
		provider.Course{ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData},
		provider.ContentItem{ID: content.ID, ExternalID: content.ExternalID, ExternalData: content.ExternalData, Snapshot: snapshotData},
	)
	if err != nil {
		return RefreshedContentItem{}, err
	}
	return RefreshedContentItem{CourseID: course.ID, HTML: fetched.HTML, HTMLFetched: fetched.HTMLFetched, Snapshot: fetched.Snapshot}, nil
}

func (m *Service) contentProviderForPrincipal(ctx context.Context, principal auth.Principal, contentItemID int64) (record.Course, record.Content, provider.Provider, error) {
	content, found, err := m.store.ContentByID(ctx, contentItemID)
	if err != nil {
		return record.Course{}, record.Content{}, nil, err
	}
	if !found {
		return record.Course{}, record.Content{}, nil, apperr.New(apperr.CodeNotFound, "Content item not found")
	}

	course, found, err := m.store.CourseByID(ctx, content.CourseID)
	if err != nil {
		return record.Course{}, record.Content{}, nil, err
	}
	if !found || course.TenantID != principal.TenantID {
		return record.Course{}, record.Content{}, nil, apperr.New(apperr.CodeNotFound, "Content item not found")
	}

	lmsProvider, err := m.providerForTenant(ctx, principal.TenantID)
	if err != nil {
		return record.Course{}, record.Content{}, nil, err
	}
	return course, content, lmsProvider, nil
}
