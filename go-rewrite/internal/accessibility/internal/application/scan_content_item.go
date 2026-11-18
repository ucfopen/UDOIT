package application

import (
	"context"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/lms"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

type LMSContentRefresher interface {
	FetchContentHTML(context.Context, auth.Principal, int64) (lms.RefreshedContentItem, error)
	UpdateContentHash(context.Context, auth.Principal, int64, string) error
}

type ScanContentItemUseCase struct {
	issueRepository  domain.HTMLIssueRepository
	contentRefresher LMSContentRefresher
	fileReferences   LMSFileReferenceService
	scanner          domain.Scanner
}

type ScanContentItemCommand struct {
	Principal     auth.Principal
	ContentItemID int64
}

func NewScanContentItemUseCase(
	issueRepository domain.HTMLIssueRepository,
	contentRefresher LMSContentRefresher,
	fileReferences LMSFileReferenceService,
	scanner domain.Scanner,
) *ScanContentItemUseCase {
	return &ScanContentItemUseCase{
		issueRepository:  issueRepository,
		contentRefresher: contentRefresher,
		fileReferences:   fileReferences,
		scanner:          scanner,
	}
}

func (u *ScanContentItemUseCase) Execute(ctx context.Context, cmd ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
	if cmd.ContentItemID <= 0 {
		return nil, apperr.Validation("Content item ID must be a valid positive integer")
	}
	content, err := u.contentRefresher.FetchContentHTML(ctx, cmd.Principal, cmd.ContentItemID)
	if err != nil {
		return nil, err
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
	if err := u.fileReferences.AddFileReferences(ctx, cmd.Principal, lms.AddFileReferencesRequest{
		CourseID:       content.CourseID,
		ContentItemIDs: []int64{cmd.ContentItemID},
		References:     references,
	}); err != nil {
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
	if err := u.contentRefresher.UpdateContentHash(ctx, cmd.Principal, cmd.ContentItemID, content.HTML); err != nil {
		return nil, err
	}
	issues, err := u.issueRepository.GetByContentItemID(ctx, cmd.ContentItemID)
	if err != nil {
		return nil, err
	}
	if issues == nil {
		issues = []*domain.HTMLIssue{}
	}
	return issues, nil
}
