package application

import (
	"context"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/lms"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

type LMSContentRefresher interface {
	FetchContentHTML(context.Context, auth.Principal, int64, map[string]any) (lms.RefreshedContentItem, error)
}

type ScanContentItemUseCase struct {
	issueRepository         domain.HTMLIssueRepository
	contentRefresher        LMSContentRefresher
	fileReferences          LMSFileReferenceService
	fileReferenceRepository domain.FileReferenceRepository
	scanner                 domain.Scanner
	contentSnapshots        domain.ContentScanSnapshotRepository
}

type ScanContentItemCommand struct {
	Principal     auth.Principal
	ContentItemID int64
}

func NewScanContentItemUseCase(
	issueRepository domain.HTMLIssueRepository,
	contentRefresher LMSContentRefresher,
	fileReferences LMSFileReferenceService,
	fileReferenceRepository domain.FileReferenceRepository,
	scanner domain.Scanner,
	contentSnapshots domain.ContentScanSnapshotRepository,
) *ScanContentItemUseCase {
	return &ScanContentItemUseCase{
		issueRepository:         issueRepository,
		contentRefresher:        contentRefresher,
		fileReferences:          fileReferences,
		fileReferenceRepository: fileReferenceRepository,
		scanner:                 scanner,
		contentSnapshots:        contentSnapshots,
	}
}

func (u *ScanContentItemUseCase) Execute(ctx context.Context, cmd ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
	if cmd.ContentItemID <= 0 {
		return nil, apperr.Validation("Content item ID must be a valid positive integer")
	}
	previous, exists, err := u.contentSnapshots.GetByContentItemID(ctx, cmd.ContentItemID)
	if err != nil {
		return nil, err
	}
	var providerSnapshot map[string]any
	if exists {
		providerSnapshot = previous.ProviderData
	}
	content, err := u.contentRefresher.FetchContentHTML(ctx, cmd.Principal, cmd.ContentItemID, providerSnapshot)
	if err != nil {
		return nil, err
	}
	if !content.HTMLFetched {
		issues, err := u.issueRepository.GetByContentItemID(ctx, cmd.ContentItemID)
		if err != nil {
			return nil, err
		}
		if issues == nil {
			issues = []*domain.HTMLIssue{}
		}
		if exists {
			providerData := content.Snapshot
			if providerData == nil {
				providerData = previous.ProviderData
			}
			if err := u.contentSnapshots.SaveMany(ctx, []domain.ContentScanSnapshot{{
				ContentItemID: cmd.ContentItemID,
				ContentHash:   previous.ContentHash,
				ProviderData:  providerData,
				LastScannedAt: previous.LastScannedAt,
			}}); err != nil {
				return nil, err
			}
		}
		return issues, nil
	}
	contentHash := hashContent(content.HTML)
	if exists && previous.ContentHash == contentHash {
		providerData := content.Snapshot
		if providerData == nil {
			providerData = previous.ProviderData
		}
		issues, err := u.issueRepository.GetByContentItemID(ctx, cmd.ContentItemID)
		if err != nil {
			return nil, err
		}
		if issues == nil {
			issues = []*domain.HTMLIssue{}
		}
		if err := u.contentSnapshots.SaveMany(ctx, []domain.ContentScanSnapshot{{
			ContentItemID: cmd.ContentItemID,
			ContentHash:   contentHash,
			ProviderData:  providerData,
			LastScannedAt: previous.LastScannedAt,
		}}); err != nil {
			return nil, err
		}
		return issues, nil
	}

	scanResult, err := u.scanner.ScanContent(ctx, []domain.ScanItem{{ContentItemID: cmd.ContentItemID, HTML: content.HTML}})
	if err != nil {
		return nil, err
	}
	for _, issue := range scanResult.Issues {
		if issue.ContentItemID != cmd.ContentItemID {
			return nil, apperr.Internal("Scanner returned an issue for a different content item")
		}
	}
	for _, reference := range scanResult.References {
		if reference.ContentItemID != cmd.ContentItemID {
			return nil, apperr.Internal("Scanner returned a reference for a different content item")
		}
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
	resolvedReferences, err := u.fileReferences.ResolveFileReferences(ctx, cmd.Principal, content.CourseID, references)
	if err != nil {
		return nil, err
	}
	fileReferences := make([]*domain.FileReference, 0, len(resolvedReferences))
	for _, reference := range resolvedReferences {
		fileReferences = append(fileReferences, domain.NewFileReference(reference.ContentItemID, reference.FileID, reference.XPath))
	}
	if err := u.fileReferenceRepository.ReplaceForContentItems(ctx, []int64{cmd.ContentItemID}, fileReferences); err != nil {
		return nil, err
	}
	if err := u.issueRepository.DeleteActiveByContentItemIDs(ctx, []int64{cmd.ContentItemID}); err != nil {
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
	if _, err := u.issueRepository.CreateMany(ctx, newIssues); err != nil {
		return nil, err
	}
	issues, err := u.issueRepository.GetByContentItemID(ctx, cmd.ContentItemID)
	if err != nil {
		return nil, err
	}
	if issues == nil {
		issues = []*domain.HTMLIssue{}
	}
	scannedAt := time.Now()
	if err := u.contentSnapshots.SaveMany(ctx, []domain.ContentScanSnapshot{{
		ContentItemID: cmd.ContentItemID,
		ContentHash:   contentHash,
		ProviderData:  content.Snapshot,
		LastScannedAt: &scannedAt,
	}}); err != nil {
		return nil, err
	}
	return issues, nil
}
