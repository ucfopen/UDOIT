package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
)

type reportIssueRepository struct{ issues []*domain.HTMLIssue }

func (r reportIssueRepository) DeleteActiveByContentItemIDs(context.Context, []int64) error {
	return nil
}

func (r reportIssueRepository) CreateMany(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) {
	return nil, nil
}

func (r reportIssueRepository) GetByCourseID(context.Context, int64) ([]*domain.HTMLIssue, error) {
	return r.issues, nil
}

func (r reportIssueRepository) GetByContentItemID(context.Context, int64) ([]*domain.HTMLIssue, error) {
	return r.issues, nil
}

func (r reportIssueRepository) GetByID(context.Context, int64) (*domain.HTMLIssue, error) {
	return nil, nil
}
func (r reportIssueRepository) Update(context.Context, *domain.HTMLIssue) error { return nil }

type reportWriter struct {
	report     *domain.Report
	failCreate bool
}

var errReportCreate = errors.New("report create failed")

func (r *reportWriter) Create(_ context.Context, report *domain.Report) (*domain.Report, error) {
	if r.failCreate {
		return nil, errReportCreate
	}
	r.report = report
	return report, nil
}

func (r *reportWriter) GetHistoryByCourseID(context.Context, int64) ([]*domain.Report, error) {
	return nil, nil
}

type reportFileIssueRepository struct{ issues []*domain.FileIssue }

func (r reportFileIssueRepository) SyncForCourse(context.Context, int64, []int64) error { return nil }

func (r reportFileIssueRepository) DeleteByFileID(context.Context, int64) error { return nil }

func (r reportFileIssueRepository) GetByID(context.Context, int64) (*domain.FileIssue, error) {
	return nil, nil
}

func (r reportFileIssueRepository) GetByFileID(context.Context, int64) (*domain.FileIssue, error) {
	return nil, nil
}

func (r reportFileIssueRepository) GetByCourseID(context.Context, int64) ([]*domain.FileIssue, error) {
	return r.issues, nil
}
func (r reportFileIssueRepository) Update(context.Context, *domain.FileIssue) error { return nil }

func TestCreateReportLinksReportToPersistedCourseScan(t *testing.T) {
	issue := domain.RehydrateHTMLIssue(5, 10, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	reports := &reportWriter{}
	fileIssue, err := domain.RehydrateFileIssue(6, 90, nil, nil, nil, time.Now(), time.Now())
	if err != nil {
		t.Fatalf("RehydrateFileIssue returned error: %v", err)
	}
	useCase := NewCreateReportUseCase(reports, reportIssueRepository{issues: []*domain.HTMLIssue{issue}}, reportFileIssueRepository{issues: []*domain.FileIssue{fileIssue}})

	if err := useCase.Execute(context.Background(), CreateReportCommand{UserID: 17, CourseID: 42, CourseScanID: 123}); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if reports.report == nil || reports.report.CourseScanID() != 123 || reports.report.CourseID() != 42 || reports.report.FileCount() != 1 {
		t.Fatalf("persisted report was not linked to scan and course: %+v", reports.report)
	}
	if reports.report.FilesTotal() != 1 || reports.report.FilesReviewed() != 0 || reports.report.FilesPendingReview() != 1 {
		t.Fatalf("unexpected file review totals: total=%d reviewed=%d pending=%d", reports.report.FilesTotal(), reports.report.FilesReviewed(), reports.report.FilesPendingReview())
	}
}

func TestCreateReportCountsHTMLIssuesAsFixedOrActiveOnly(t *testing.T) {
	activeIssue := domain.RehydrateHTMLIssue(5, 10, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	fixedIssue := domain.RehydrateHTMLIssue(6, 10, "heading_order", "/html/body/h2", domain.IssueStatusFixed, domain.IssueSeveritySuggestion, 17, time.Now(), nil, time.Now(), time.Now())
	reports := &reportWriter{}
	useCase := NewCreateReportUseCase(reports, reportIssueRepository{issues: []*domain.HTMLIssue{activeIssue, fixedIssue}}, reportFileIssueRepository{})

	if err := useCase.Execute(context.Background(), CreateReportCommand{CourseID: 42, CourseScanID: 123}); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if reports.report.ErrorCount() != 1 || reports.report.SuggestionCount() != 0 || reports.report.ContentFixed() != 1 || reports.report.ContentResolved() != 0 {
		t.Fatalf("unexpected HTML issue totals: errors=%d suggestions=%d fixed=%d resolved=%d", reports.report.ErrorCount(), reports.report.SuggestionCount(), reports.report.ContentFixed(), reports.report.ContentResolved())
	}
}

func TestCreateReportReturnsRepositoryFailureWithoutPublishingReport(t *testing.T) {
	reports := &reportWriter{failCreate: true}
	useCase := NewCreateReportUseCase(reports, reportIssueRepository{}, reportFileIssueRepository{})
	err := useCase.Execute(context.Background(), CreateReportCommand{CourseID: 42, CourseScanID: 123})
	if !errors.Is(err, errReportCreate) {
		t.Fatalf("Execute error = %v, want report persistence error", err)
	}
	if reports.report != nil {
		t.Fatal("report was retained after persistence failure")
	}
}
