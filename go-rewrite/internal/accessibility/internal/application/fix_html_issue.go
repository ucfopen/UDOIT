package application

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

type HTMLContentUpdater interface {
	UpdateContentHTML(context.Context, auth.Principal, int64, string) error
}

type FixHTMLIssueUseCase struct {
	issueRepository domain.HTMLIssueRepository
	contentUpdater  HTMLContentUpdater
}

type FixHTMLIssueCommand struct {
	Principal auth.Principal
	IssueID   int64
	HTML      string
}

func NewFixHTMLIssueUseCase(issueRepository domain.HTMLIssueRepository, contentUpdater HTMLContentUpdater) *FixHTMLIssueUseCase {
	return &FixHTMLIssueUseCase{
		issueRepository: issueRepository,
		contentUpdater:  contentUpdater,
	}
}

type FixHTMLIssueResult struct {
	ID            int64          `json:"id,omitempty"`
	ContentItemID int64          `json:"contentItemId,omitempty"`
	ScanRuleID    string         `json:"scanRuleId"`
	ContentXPath  string         `json:"contentXPath"`
	Status        string         `json:"status"`
	Severity      string         `json:"severity"`
	Details       map[string]any `json:"details"`
	FixedBy       int64          `json:"fixedBy,omitempty"`
	FixedAt       string         `json:"fixedAt,omitempty"`
}

func (u *FixHTMLIssueUseCase) Execute(ctx context.Context, cmd FixHTMLIssueCommand) (FixHTMLIssueResult, error) {
	issue, err := u.issueRepository.GetByID(ctx, cmd.IssueID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && issue == nil) {
		return FixHTMLIssueResult{}, apperr.New(apperr.CodeNotFound, "HTML issue not found")
	}
	if err != nil {
		return FixHTMLIssueResult{}, err
	}

	if err := u.contentUpdater.UpdateContentHTML(ctx, cmd.Principal, issue.ContentItemID(), cmd.HTML); err != nil {
		return FixHTMLIssueResult{}, err
	}

	issue.MarkAsFixed(cmd.Principal.AgentID)
	if err := u.issueRepository.Update(ctx, issue); err != nil {
		return FixHTMLIssueResult{}, err
	}
	result := FixHTMLIssueResult{
		ID: issue.ID(), ContentItemID: issue.ContentItemID(), ScanRuleID: issue.ScanRule().String(),
		ContentXPath: issue.ContentXPath(), Status: issue.Status().String(), Severity: issue.Severity().String(),
		Details: issue.Details(), FixedBy: issue.FixedBy(),
	}
	if !issue.FixedAt().IsZero() {
		result.FixedAt = issue.FixedAt().Format(time.RFC3339)
	}
	return result, nil
}
