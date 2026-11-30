package application

import (
	"context"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/lms"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

type LMSDataService interface {
	SynchronizeCourse(ctx context.Context, principal auth.Principal, courseID int64, snapshots map[int64]map[string]any) (lms.CourseSynchronization, error)
}

type CourseContentAuthorizer interface {
	CanReadCourseContent(ctx context.Context, principal auth.Principal, courseID int64) (bool, error)
}

type LMSFileReferenceService interface {
	ResolveFileReferences(ctx context.Context, principal auth.Principal, courseID int64, references []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error)
}

type ScanReportCreator interface {
	Execute(context.Context, CreateReportCommand) error
}

type ScanCourseResult struct {
	Issues              []*domain.HTMLIssue
	Files               []ScanFileResult
	HierarchyNodes      []ScanHierarchyNode
	ResourceMemberships []ScanResourceMembership
}

type ScanHierarchyNode struct {
	ExternalID       string         `json:"externalId"`
	ParentExternalID string         `json:"parentExternalId,omitempty"`
	Kind             string         `json:"kind"`
	Title            string         `json:"title"`
	Position         int64          `json:"position"`
	ExternalData     map[string]any `json:"externalData,omitempty"`
}

type ScanResourceMembership struct {
	ExternalID          string         `json:"externalId"`
	HierarchyExternalID string         `json:"hierarchyExternalId"`
	ResourceKind        string         `json:"resourceKind"`
	ResourceExternalID  string         `json:"resourceExternalId"`
	ResourceID          int64          `json:"resourceId"`
	Position            int64          `json:"position"`
	ExternalData        map[string]any `json:"externalData,omitempty"`
}

type ScanFileResult struct {
	ID                int64                     `json:"id"`
	CourseID          int64                     `json:"courseId"`
	IsReplacement     bool                      `json:"isReplacement"`
	Reviewed          bool                      `json:"reviewed"`
	ReplacementFileID *int64                    `json:"replacementFileId,omitempty"`
	FileName          string                    `json:"fileName"`
	FileType          string                    `json:"fileType"`
	UpdatedAt         time.Time                 `json:"updatedAt"`
	FileSize          int64                     `json:"fileSize"`
	DownloadURL       string                    `json:"downloadUrl"`
	ExternalID        string                    `json:"externalId"`
	ExternalData      map[string]any            `json:"externalData"`
	References        []ScanFileReferenceResult `json:"references"`
}

type ScanFileReferenceResult struct {
	ContentItemID int64  `json:"contentItemId"`
	XPath         string `json:"xpath"`
}

type ScanCourseUseCase struct {
	htmlIssueRepository     domain.HTMLIssueRepository
	fileIssueRepository     domain.FileIssueRepository
	lmsDataService          LMSDataService
	fileReferenceRepository domain.FileReferenceRepository
	lmsFileReferences       LMSFileReferenceService
	scanner                 domain.Scanner
	scanRepository          domain.CourseScanRepository
	reportCreator           ScanReportCreator
	contentSnapshots        domain.ContentScanSnapshotRepository
}

func NewScanCourseUseCase(
	htmlIssueRepository domain.HTMLIssueRepository,
	fileIssueRepository domain.FileIssueRepository,
	lmsDataService LMSDataService,
	lmsFileReferences LMSFileReferenceService,
	fileReferenceRepository domain.FileReferenceRepository,
	scanner domain.Scanner,
	scanRepository domain.CourseScanRepository,
	reportCreator ScanReportCreator,
	contentSnapshots domain.ContentScanSnapshotRepository,
) *ScanCourseUseCase {
	return &ScanCourseUseCase{
		htmlIssueRepository:     htmlIssueRepository,
		fileIssueRepository:     fileIssueRepository,
		lmsDataService:          lmsDataService,
		lmsFileReferences:       lmsFileReferences,
		fileReferenceRepository: fileReferenceRepository,
		scanner:                 scanner,
		scanRepository:          scanRepository,
		reportCreator:           reportCreator,
		contentSnapshots:        contentSnapshots,
	}
}

func (u *ScanCourseUseCase) Execute(ctx context.Context, principal auth.Principal, courseID int64) (ScanCourseResult, error) {
	return u.ExecuteWithProgress(ctx, principal, courseID, nil)
}

func (u *ScanCourseUseCase) ExecuteWithProgress(ctx context.Context, principal auth.Principal, courseID int64, progress func(string)) (ScanCourseResult, error) {
	if progress != nil {
		progress("synchronizing")
	}
	currentSnapshots, err := u.contentSnapshots.GetByCourseID(ctx, courseID)
	if err != nil {
		return ScanCourseResult{}, err
	}
	providerSnapshots := make(map[int64]map[string]any, len(currentSnapshots))
	for id, snapshot := range currentSnapshots {
		providerSnapshots[id] = snapshot.ProviderData
	}
	scan := domain.NewCourseScan(courseID, principal.AgentID, time.Now())
	scan, err = u.scanRepository.Start(ctx, scan)
	if err != nil {
		return ScanCourseResult{}, err
	}
	if scan == nil {
		return ScanCourseResult{}, apperr.Internal("Course scan repository returned no persisted scan")
	}

	scanData, err := u.lmsDataService.SynchronizeCourse(ctx, principal, courseID, providerSnapshots)
	if err != nil {
		return ScanCourseResult{}, err
	}

	fileIDs := make([]int64, len(scanData.Files))
	for i, file := range scanData.Files {
		fileIDs[i] = file.ID
	}
	if err := u.fileIssueRepository.SyncForCourse(ctx, courseID, fileIDs); err != nil {
		return ScanCourseResult{}, err
	}

	scanItems := make([]domain.ScanItem, 0, len(scanData.Contents))
	contentItemIDs := make([]int64, 0, len(scanData.Contents))
	scannedItemIDs := make(map[int64]struct{}, len(scanData.Contents))
	pendingSnapshots := make([]domain.ContentScanSnapshot, 0, len(scanData.Contents))
	for _, content := range scanData.Contents {
		previous, existed := currentSnapshots[content.ID]
		if !content.HTMLFetched {
			if !existed || previous.ContentHash == "" {
				return ScanCourseResult{}, apperr.Internal("LMS skipped fetching content without an accessibility snapshot")
			}
			providerData := content.Snapshot
			if providerData == nil {
				providerData = previous.ProviderData
			}
			pendingSnapshots = append(pendingSnapshots, domain.ContentScanSnapshot{
				ContentItemID: content.ID, ContentHash: previous.ContentHash,
				ProviderData: providerData, LastScannedAt: previous.LastScannedAt,
			})
			continue
		}
		contentHash := hashContent(content.HTML)
		if existed && previous.ContentHash == contentHash {
			providerData := content.Snapshot
			if providerData == nil {
				providerData = previous.ProviderData
			}
			pendingSnapshots = append(pendingSnapshots, domain.ContentScanSnapshot{
				ContentItemID: content.ID, ContentHash: contentHash,
				ProviderData: providerData, LastScannedAt: previous.LastScannedAt,
			})
			continue
		}
		scanItems = append(scanItems, domain.ScanItem{ContentItemID: content.ID, HTML: content.HTML})
		contentItemIDs = append(contentItemIDs, content.ID)
		scannedItemIDs[content.ID] = struct{}{}
		pendingSnapshots = append(pendingSnapshots, domain.ContentScanSnapshot{
			ContentItemID: content.ID, ContentHash: contentHash,
			ProviderData: content.Snapshot,
		})
	}

	if progress != nil {
		progress("scanning")
	}
	scanResult := domain.ScanContentResult{}
	if len(scanItems) > 0 {
		scanResult, err = u.scanner.ScanContent(ctx, scanItems)
		if err != nil {
			return ScanCourseResult{}, err
		}
	}

	if progress != nil {
		progress("saving")
	}
	if err := u.htmlIssueRepository.DeleteActiveByContentItemIDs(ctx, contentItemIDs); err != nil {
		return ScanCourseResult{}, err
	}

	references := make([]lms.FileReferenceInput, len(scanResult.References))
	for i, reference := range scanResult.References {
		references[i] = lms.FileReferenceInput{
			ContentItemID: reference.ContentItemID,
			Kind:          reference.Kind,
			TagName:       reference.TagName,
			Attribute:     reference.Attribute,
			Value:         reference.Value,
			XPath:         reference.XPath,
		}
	}
	resolvedReferences, err := u.lmsFileReferences.ResolveFileReferences(ctx, principal, courseID, references)
	if err != nil {
		return ScanCourseResult{}, err
	}
	fileReferences := make([]*domain.FileReference, 0, len(resolvedReferences))
	for _, reference := range resolvedReferences {
		fileReferences = append(fileReferences, domain.NewFileReference(reference.ContentItemID, reference.FileID, reference.XPath))
	}
	if err := u.fileReferenceRepository.ReplaceForContentItems(ctx, contentItemIDs, fileReferences); err != nil {
		return ScanCourseResult{}, err
	}

	newIssues := make([]*domain.HTMLIssue, 0, len(scanResult.Issues))
	for _, result := range scanResult.Issues {
		newIssues = append(newIssues, domain.NewHTMLIssue(
			result.ContentItemID,
			result.ScanRule,
			result.ContentXPath,
			domain.IssueStatusActive,
			result.Severity,
			result.Details,
		))
	}

	if _, err := u.htmlIssueRepository.CreateMany(ctx, newIssues); err != nil {
		return ScanCourseResult{}, err
	}
	issues, err := u.htmlIssueRepository.GetByCourseID(ctx, courseID)
	if err != nil {
		return ScanCourseResult{}, err
	}
	scanRules := make(map[string]int)
	for _, issue := range issues {
		if issue.Status() == domain.IssueStatusActive {
			scanRules[issue.ScanRule().String()]++
		}
	}
	scannerVersion := ""
	if versioned, ok := u.scanner.(interface{ Version() string }); ok {
		scannerVersion = versioned.Version()
	}
	if err := u.reportCreator.Execute(ctx, CreateReportCommand{
		UserID: principal.AgentID, CourseID: courseID, CourseScanID: scan.ID(),
		ItemsScanned: len(scanItems), ScanRules: scanRules, ScannerVersion: scannerVersion,
	}); err != nil {
		return ScanCourseResult{}, err
	}
	scannedAt := time.Now()
	for i := range pendingSnapshots {
		if _, scanned := scannedItemIDs[pendingSnapshots[i].ContentItemID]; scanned {
			pendingSnapshots[i].LastScannedAt = &scannedAt
		}
	}
	scan.Complete(scannedAt)
	if err := u.scanRepository.Complete(ctx, scan); err != nil {
		return ScanCourseResult{}, err
	}
	if err := u.contentSnapshots.SaveMany(ctx, pendingSnapshots); err != nil {
		return ScanCourseResult{}, err
	}
	if issues == nil {
		issues = []*domain.HTMLIssue{}
	}
	result := ScanCourseResult{
		Issues: issues, Files: make([]ScanFileResult, 0, len(scanData.Files)),
		HierarchyNodes:      make([]ScanHierarchyNode, len(scanData.HierarchyNodes)),
		ResourceMemberships: make([]ScanResourceMembership, 0, len(scanData.ResourceMemberships)),
	}
	for i, node := range scanData.HierarchyNodes {
		result.HierarchyNodes[i] = ScanHierarchyNode{
			ExternalID: node.ExternalID, ParentExternalID: node.ParentExternalID,
			Kind: node.Kind, Title: node.Title, Position: node.Position, ExternalData: node.ExternalData,
		}
	}
	contentIDsByExternalID := make(map[string]int64, len(scanData.Contents))
	for _, content := range scanData.Contents {
		contentIDsByExternalID[content.ExternalID] = content.ID
	}
	fileIDsByExternalID := make(map[string]int64, len(scanData.Files))
	for _, file := range scanData.Files {
		fileIDsByExternalID[file.ExternalID] = file.ID
	}
	for _, membership := range scanData.ResourceMemberships {
		var resourceID int64
		switch membership.ResourceKind {
		case "content":
			resourceID = contentIDsByExternalID[membership.ResourceExternalID]
		case "file":
			resourceID = fileIDsByExternalID[membership.ResourceExternalID]
		default:
			continue
		}
		if resourceID == 0 {
			continue
		}
		result.ResourceMemberships = append(result.ResourceMemberships, ScanResourceMembership{
			ExternalID: membership.ExternalID, HierarchyExternalID: membership.HierarchyExternalID,
			ResourceKind: membership.ResourceKind, ResourceExternalID: membership.ResourceExternalID,
			ResourceID: resourceID, Position: membership.Position, ExternalData: membership.ExternalData,
		})
	}
	for _, file := range scanData.Files {
		fileIssue, err := u.fileIssueRepository.GetByFileID(ctx, file.ID)
		if err != nil {
			return ScanCourseResult{}, err
		}
		references, err := u.fileReferenceRepository.GetByFileID(ctx, file.ID)
		if err != nil {
			return ScanCourseResult{}, err
		}
		fileResult := ScanFileResult{
			ID: file.ID, CourseID: file.CourseID, IsReplacement: file.IsReplacement,
			FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt,
			FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID,
			ExternalData: file.ExternalData, References: make([]ScanFileReferenceResult, 0, len(references)),
		}
		if fileIssue != nil {
			fileResult.Reviewed = fileIssue.IsReviewed()
			if replacementID, exists := fileIssue.ReplacementFileID(); exists {
				fileResult.ReplacementFileID = &replacementID
			}
		}
		for _, reference := range references {
			fileResult.References = append(fileResult.References, ScanFileReferenceResult{
				ContentItemID: reference.ContentItemID,
				XPath:         reference.XPath,
			})
		}
		result.Files = append(result.Files, fileResult)
	}
	return result, nil
}
