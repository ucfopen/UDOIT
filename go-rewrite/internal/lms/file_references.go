package lms

import (
	"context"
	"strconv"

	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/shared/auth"
)

type FileReferenceInput struct {
	ContentItemID int64
	Kind          string
	TagName       string
	Attribute     string
	Value         string
	XPath         string
}

type ResolvedFileReference struct {
	ContentItemID int64
	FileID        int64
	XPath         string
}

// ResolveFileReferences translates LMS file IDs/URLs to local file rows. The
// LMS boundary does not persist references; accessibility owns that read model.
func (m *Service) ResolveFileReferences(ctx context.Context, principal auth.Principal, courseID int64, references []FileReferenceInput) ([]ResolvedFileReference, error) {
	course, err := m.GetCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	if course.TenantID != principal.TenantID || (principal.CourseID > 0 && principal.CourseID != courseID) {
		return nil, notFound("Course not found")
	}
	contentItems, err := m.contentByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	contentExternalIDs := make(map[int64]string, len(contentItems))
	contentIDsByExternalID := make(map[string]int64, len(contentItems))
	for _, item := range contentItems {
		contentExternalIDs[item.ID] = item.ExternalID
		contentIDsByExternalID[item.ExternalID] = item.ID
	}
	externalReferences := make([]provider.Reference, 0, len(references))
	for _, reference := range references {
		contentExternalID, ok := contentExternalIDs[reference.ContentItemID]
		if !ok || contentExternalID == "" {
			continue
		}
		externalReferences = append(externalReferences, provider.Reference{
			ContentExternalID: contentExternalID, Kind: reference.Kind, TagName: reference.TagName,
			Attribute: reference.Attribute, Value: reference.Value, XPath: reference.XPath,
		})
	}
	files, err := m.GetFilesByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	externalFiles := make([]provider.File, len(files))
	fileIDsByExternalID := make(map[string]int64, len(files))
	for i, file := range files {
		externalFiles[i] = provider.File{
			FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt,
			FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID,
			ExternalData: file.ExternalData,
		}
		fileIDsByExternalID[file.ExternalID] = file.ID
	}
	providerAdapter, err := m.providerForTenant(ctx, principal.TenantID)
	if err != nil {
		return nil, err
	}
	resolved, err := providerAdapter.ResolveFileReferences(
		ctx,
		provider.Course{ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData},
		externalReferences, externalFiles,
	)
	if err != nil {
		return nil, err
	}
	result := make([]ResolvedFileReference, 0, len(resolved))
	seen := make(map[string]struct{}, len(resolved))
	for _, reference := range resolved {
		contentID, contentOK := contentIDsByExternalID[reference.ContentExternalID]
		fileID, fileOK := fileIDsByExternalID[reference.FileExternalID]
		if !contentOK || !fileOK {
			continue
		}
		key := strconv.FormatInt(contentID, 10) + ":" + strconv.FormatInt(fileID, 10) + ":" + reference.XPath
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, ResolvedFileReference{
			ContentItemID: contentID, FileID: fileID, XPath: reference.XPath,
		})
	}
	return result, nil
}
