package application

import (
	"context"

	"rewritetest/internal/accessibility/internal/domain"
)

type GetReportHistoryUseCase struct {
	reportRepository domain.ReportRepository
}

type GetReportHistoryQuery struct {
	CourseID int64
}

func NewGetReportHistoryUseCase(reportRepository domain.ReportRepository) *GetReportHistoryUseCase {
	return &GetReportHistoryUseCase{reportRepository: reportRepository}
}

func (u *GetReportHistoryUseCase) Execute(ctx context.Context, query GetReportHistoryQuery) ([]*domain.Report, error) {
	return u.reportRepository.GetHistoryByCourseID(ctx, query.CourseID)
}
