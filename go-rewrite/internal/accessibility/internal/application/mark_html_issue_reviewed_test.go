package application

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/accessibility/internal/infrastructure"
	"rewritetest/internal/shared/apperr"
)

func TestUnreviewRestoresReviewedIssueToActiveAndClearsReviewMetadata(t *testing.T) {
	reviewedAt := time.Now().Add(-time.Hour)
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusMarkedAsReviewed, domain.IssueSeverityError, 17, reviewedAt, nil, reviewedAt, reviewedAt)
	var updated *domain.HTMLIssue
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return issue, nil },
		UpdateFunc:  func(_ context.Context, got *domain.HTMLIssue) error { updated = got; return nil },
	}
	useCase := NewHtmlIssueReviewedUseCase(repo)

	if err := useCase.Unreview(context.Background(), MarkHTMLReviewedCommand{UserID: 17, IssueID: issue.ID()}); err != nil {
		t.Fatalf("Unreview returned error: %v", err)
	}
	if updated != issue || issue.Status() != domain.IssueStatusActive {
		t.Fatalf("issue was not restored to active: %+v", issue)
	}
	if issue.FixedBy() != 0 || !issue.FixedAt().IsZero() {
		t.Fatalf("review metadata was not cleared: fixedBy=%d fixedAt=%v", issue.FixedBy(), issue.FixedAt())
	}
	if !issue.UpdatedAt().After(reviewedAt) {
		t.Fatalf("updated timestamp was not advanced: %v", issue.UpdatedAt())
	}
}

func TestUnreviewActiveIssueIsIdempotent(t *testing.T) {
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	updates := 0
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return issue, nil },
		UpdateFunc:  func(context.Context, *domain.HTMLIssue) error { updates++; return nil },
	}
	useCase := NewHtmlIssueReviewedUseCase(repo)

	if err := useCase.Unreview(context.Background(), MarkHTMLReviewedCommand{IssueID: issue.ID()}); err != nil {
		t.Fatalf("Unreview returned error: %v", err)
	}
	if issue.Status() != domain.IssueStatusActive || updates != 0 {
		t.Fatalf("active issue unreview was not idempotent: status=%q updates=%d", issue.Status(), updates)
	}
}

func TestUnreviewFixedIssueReturnsConflictWithoutUpdating(t *testing.T) {
	fixedAt := time.Now().Add(-time.Hour)
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusFixed, domain.IssueSeverityError, 17, fixedAt, nil, fixedAt, fixedAt)
	updates := 0
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return issue, nil },
		UpdateFunc:  func(context.Context, *domain.HTMLIssue) error { updates++; return nil },
	}
	useCase := NewHtmlIssueReviewedUseCase(repo)

	err := useCase.Unreview(context.Background(), MarkHTMLReviewedCommand{IssueID: issue.ID()})
	if !apperr.IsCode(err, apperr.CodeConflict) {
		t.Fatalf("Unreview error = %v, want conflict", err)
	}
	if issue.Status() != domain.IssueStatusFixed || issue.FixedBy() != 17 || !issue.FixedAt().Equal(fixedAt) || updates != 0 {
		t.Fatalf("fixed issue was modified: status=%q fixedBy=%d fixedAt=%v updates=%d", issue.Status(), issue.FixedBy(), issue.FixedAt(), updates)
	}
}

func TestUnreviewReturnsNotFound(t *testing.T) {
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return nil, sql.ErrNoRows },
	}
	useCase := NewHtmlIssueReviewedUseCase(repo)
	err := useCase.Unreview(context.Background(), MarkHTMLReviewedCommand{IssueID: 42})
	if !apperr.IsCode(err, apperr.CodeNotFound) {
		t.Fatalf("Unreview error = %v, want not found", err)
	}
}

func TestUnreviewReturnsRepositoryErrors(t *testing.T) {
	wantErr := errors.New("repository unavailable")
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return nil, wantErr },
	}
	useCase := NewHtmlIssueReviewedUseCase(repo)
	if err := useCase.Unreview(context.Background(), MarkHTMLReviewedCommand{IssueID: 42}); !errors.Is(err, wantErr) {
		t.Fatalf("Unreview error = %v, want %v", err, wantErr)
	}
}
