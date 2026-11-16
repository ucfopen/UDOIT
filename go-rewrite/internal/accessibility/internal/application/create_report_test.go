package application

import (
	"context"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
)

type reportIssueRepository struct{ issues []*domain.HTMLIssue }

func (r reportIssueRepository) DeleteByContentItemIDs(context.Context, []int64) error { return nil }
func (r reportIssueRepository) CreateMany(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) {
	return nil, nil
}
func (r reportIssueRepository) GetByCourseID(context.Context, int64) ([]*domain.HTMLIssue, error) {
	return r.issues, nil
}
func (r reportIssueRepository) GetByID(context.Context, int64) (*domain.HTMLIssue, error) {
	return nil, nil
}
func (r reportIssueRepository) Update(context.Context, *domain.HTMLIssue) error { return nil }

type reportWriter struct{ report *domain.Report }

func (r *reportWriter) Create(_ context.Context, report *domain.Report) (*domain.Report, error) {
	r.report = report
	return report, nil
}

func (r *reportWriter) GetLatestCompletedByCourseID(context.Context, int64) (*domain.Report, error) {
	return r.report, nil
}

type reportFileIssueRepository struct{ issues []*domain.FileIssue }

func (r reportFileIssueRepository) SyncForCourse(context.Context, int64, []int64) error { return nil }
func (r reportFileIssueRepository) DeleteByFileID(context.Context, int64) error         { return nil }
func (r reportFileIssueRepository) GetByID(context.Context, int64) (*domain.FileIssue, error) {
	return nil, nil
}
func (r reportFileIssueRepository) GetByCourseID(context.Context, int64) ([]*domain.FileIssue, error) {
	return r.issues, nil
}
func (r reportFileIssueRepository) Update(context.Context, *domain.FileIssue) error { return nil }

func TestCreateReportLinksReportToPersistedCourseScan(t *testing.T) {
	issue := domain.RehydrateHTMLIssue(5, 10, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	reports := &reportWriter{}
	fileIssue, err := domain.RehydrateFileIssue(6, 90, nil, nil, time.Now(), time.Now())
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
}
