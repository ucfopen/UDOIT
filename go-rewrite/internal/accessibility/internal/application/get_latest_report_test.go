package application

import (
	"context"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
)

type latestReportRepository struct{ report *domain.Report }

func (r latestReportRepository) Create(context.Context, *domain.Report) (*domain.Report, error) {
	return r.report, nil
}
func (r latestReportRepository) GetLatestCompletedByCourseID(context.Context, int64) (*domain.Report, error) {
	return r.report, nil
}

type latestReportHTMLIssues struct{ issues []*domain.HTMLIssue }

func (r latestReportHTMLIssues) DeleteByContentItemIDs(context.Context, []int64) error { return nil }
func (r latestReportHTMLIssues) CreateMany(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) {
	return nil, nil
}
func (r latestReportHTMLIssues) GetByCourseID(context.Context, int64) ([]*domain.HTMLIssue, error) {
	return r.issues, nil
}
func (r latestReportHTMLIssues) GetByID(context.Context, int64) (*domain.HTMLIssue, error) {
	return nil, nil
}
func (r latestReportHTMLIssues) Update(context.Context, *domain.HTMLIssue) error { return nil }

type latestReportFileIssues struct{ issues []*domain.FileIssue }

func (r latestReportFileIssues) SyncForCourse(context.Context, int64, []int64) error { return nil }
func (r latestReportFileIssues) DeleteByFileID(context.Context, int64) error         { return nil }
func (r latestReportFileIssues) GetByID(context.Context, int64) (*domain.FileIssue, error) {
	return nil, nil
}
func (r latestReportFileIssues) GetByCourseID(context.Context, int64) ([]*domain.FileIssue, error) {
	return r.issues, nil
}
func (r latestReportFileIssues) Update(context.Context, *domain.FileIssue) error { return nil }

func TestGetLatestReportReturnsReportAndCurrentCourseIssues(t *testing.T) {
	createdAt := time.Now()
	issue := domain.RehydrateHTMLIssue(5, 10, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, map[string]any{"message": "add alt"}, createdAt, createdAt)
	fileIssue, err := domain.RehydrateFileIssue(6, 90, nil, nil, createdAt, createdAt)
	if err != nil {
		t.Fatalf("RehydrateFileIssue returned error: %v", err)
	}
	report := domain.RehydratePersistedReport(7, 42, 123, 1, 0, 1, 17, 0, 0, createdAt, createdAt)
	useCase := NewGetLatestReportUseCase(
		latestReportRepository{report: report},
		latestReportHTMLIssues{issues: []*domain.HTMLIssue{issue}},
		latestReportFileIssues{issues: []*domain.FileIssue{fileIssue}},
	)

	result, err := useCase.Execute(context.Background(), GetLatestReportQuery{CourseID: 42})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if result.Report.ID() != 7 || result.Report.CourseScanID() != 123 {
		t.Fatalf("unexpected report returned: %+v", result.Report)
	}
	if len(result.HTMLIssues) != 1 || result.HTMLIssues[0].ID() != 5 {
		t.Fatalf("unexpected current HTML issues: %+v", result.HTMLIssues)
	}
	if len(result.FileIssues) != 1 || result.FileIssues[0].ID() != 6 {
		t.Fatalf("unexpected current file issues: %+v", result.FileIssues)
	}
}

func TestGetLatestReportReturnsNotFoundWhenNoCompletedReportExists(t *testing.T) {
	useCase := NewGetLatestReportUseCase(
		latestReportRepository{}, latestReportHTMLIssues{}, latestReportFileIssues{},
	)
	if _, err := useCase.Execute(context.Background(), GetLatestReportQuery{CourseID: 42}); err == nil {
		t.Fatal("Execute returned nil error, want not found")
	}
}
