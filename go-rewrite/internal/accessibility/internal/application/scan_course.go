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

func (u *ScanCourseUseCase) Execute(ctx context.Context, principal auth.Principal, courseID int64) ([]*domain.HTMLIssue, error) {
	return u.ExecuteWithProgress(ctx, principal, courseID, nil)
}

func (u *ScanCourseUseCase) ExecuteWithProgress(ctx context.Context, principal auth.Principal, courseID int64, progress func(string)) ([]*domain.HTMLIssue, error) {
	if progress != nil {
		progress("synchronizing")
	}
	currentSnapshots, err := u.contentSnapshots.GetByCourseID(ctx, courseID)
	if err != nil {
		return nil, err
	}
	providerSnapshots := make(map[int64]map[string]any, len(currentSnapshots))
	for id, snapshot := range currentSnapshots {
		providerSnapshots[id] = snapshot.ProviderData
	}
	scan := domain.NewCourseScan(courseID, principal.AgentID, time.Now())
	scan, err = u.scanRepository.Start(ctx, scan)
	if err != nil {
		return nil, err
	}
	if scan == nil {
		return nil, apperr.Internal("Course scan repository returned no persisted scan")
	}

	scanData, err := u.lmsDataService.SynchronizeCourse(ctx, principal, courseID, providerSnapshots)
	if err != nil {
		return nil, err
	}

	fileIDs := make([]int64, len(scanData.Files))
	for i, file := range scanData.Files {
		fileIDs[i] = file.ID
	}
	if err := u.fileIssueRepository.SyncForCourse(ctx, courseID, fileIDs); err != nil {
		return nil, err
	}

	scanItems := make([]domain.ScanItem, 0, len(scanData.Contents))
	contentItemIDs := make([]int64, 0, len(scanData.Contents))
	scannedItemIDs := make(map[int64]struct{}, len(scanData.Contents))
	pendingSnapshots := make([]domain.ContentScanSnapshot, 0, len(scanData.Contents))
	for _, content := range scanData.Contents {
		previous, existed := currentSnapshots[content.ID]
		if !content.HTMLFetched {
			if !existed || previous.ContentHash == "" {
				return nil, apperr.Internal("LMS skipped fetching content without an accessibility snapshot")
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
			return nil, err
		}
	}

	if progress != nil {
		progress("saving")
	}
	if err := u.htmlIssueRepository.DeleteActiveByContentItemIDs(ctx, contentItemIDs); err != nil {
		return nil, err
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
		return nil, err
	}
	fileReferences := make([]*domain.FileReference, 0, len(resolvedReferences))
	for _, reference := range resolvedReferences {
		fileReferences = append(fileReferences, domain.NewFileReference(reference.ContentItemID, reference.FileID, reference.XPath))
	}
	if err := u.fileReferenceRepository.ReplaceForContentItems(ctx, contentItemIDs, fileReferences); err != nil {
		return nil, err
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
		return nil, err
	}
	issues, err := u.htmlIssueRepository.GetByCourseID(ctx, courseID)
	if err != nil {
		return nil, err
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
		return nil, err
	}
	scannedAt := time.Now()
	for i := range pendingSnapshots {
		if _, scanned := scannedItemIDs[pendingSnapshots[i].ContentItemID]; scanned {
			pendingSnapshots[i].LastScannedAt = &scannedAt
		}
	}
	scan.Complete(scannedAt)
	if err := u.scanRepository.Complete(ctx, scan); err != nil {
		return nil, err
	}
	if err := u.contentSnapshots.SaveMany(ctx, pendingSnapshots); err != nil {
		return nil, err
	}
	if issues == nil {
		issues = []*domain.HTMLIssue{}
	}
	return issues, nil
}
