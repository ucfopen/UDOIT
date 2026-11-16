package application

import (
	"context"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
)

type reportHistoryRepository struct {
	reports []*domain.Report
}

func (r reportHistoryRepository) Create(context.Context, *domain.Report) (*domain.Report, error) {
	return nil, nil
}
func (r reportHistoryRepository) GetHistoryByCourseID(_ context.Context, courseID int64) ([]*domain.Report, error) {
	if courseID != 42 {
		return nil, nil
	}
	return r.reports, nil
}

func TestGetReportHistoryReturnsSummariesInRepositoryOrder(t *testing.T) {
	created := time.Now()
	newest := domain.RehydrateReportSummary(8, 42, 124, 3, 0, 0, 4, map[string]int{"image_alt": 3}, 0, 0, 0, "v1", 17, 0, 0, created, created)
	oldest := domain.RehydrateReportSummary(7, 42, 123, 1, 0, 0, 2, map[string]int{"image_alt": 1}, 0, 0, 0, "v1", 17, 0, 0, created.Add(-time.Hour), created.Add(-time.Hour))
	useCase := NewGetReportHistoryUseCase(reportHistoryRepository{reports: []*domain.Report{newest, oldest}})

	reports, err := useCase.Execute(context.Background(), GetReportHistoryQuery{CourseID: 42})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(reports) != 2 || reports[0].ID() != 8 || reports[1].ID() != 7 {
		t.Fatalf("unexpected history order: %+v", reports)
	}
	if reports[0].ScanRules()["image_alt"] != 3 || reports[1].ItemsScanned() != 2 {
		t.Fatalf("report history lost persisted summary values: %+v", reports)
	}
}
