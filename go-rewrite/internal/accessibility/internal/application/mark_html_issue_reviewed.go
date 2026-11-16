package application

import (
	"context"
	"database/sql"
	"errors"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/shared/apperr"
)

type MarkHtmlAsReviewedUseCase struct {
	HTMLissueRepository domain.HTMLIssueRepository
}

type MarkHTMLReviewedCommand struct {
	UserID  int64
	IssueID int64
}

func NewHtmlIssueReviewedUseCase(HTMLissueRepository domain.HTMLIssueRepository) *MarkHtmlAsReviewedUseCase {
	return &MarkHtmlAsReviewedUseCase{HTMLissueRepository: HTMLissueRepository}
}

func (u *MarkHtmlAsReviewedUseCase) Execute(ctx context.Context, cmd MarkHTMLReviewedCommand) error {
	issue, err := u.HTMLissueRepository.GetByID(ctx, cmd.IssueID)

	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeNotFound, "HTML issue not found")
	}

	issue.MarkAsReviewed(cmd.UserID)

	return u.HTMLissueRepository.Update(ctx, issue)
}

func (u *MarkHtmlAsReviewedUseCase) Unreview(ctx context.Context, cmd MarkHTMLReviewedCommand) error {
	issue, err := u.HTMLissueRepository.GetByID(ctx, cmd.IssueID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && issue == nil) {
		return apperr.New(apperr.CodeNotFound, "HTML issue not found")
	}
	if err != nil {
		return err
	}
	if issue.Status() == domain.IssueStatusActive {
		return nil
	}
	if err := issue.Unreview(); err != nil {
		return err
	}
	return u.HTMLissueRepository.Update(ctx, issue)
}
