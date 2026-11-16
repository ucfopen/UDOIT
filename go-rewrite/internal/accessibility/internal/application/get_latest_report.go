package application

import (
	"context"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/shared/apperr"
)

type GetLatestReportUseCase struct {
	reportRepository    domain.ReportRepository
	htmlIssueRepository domain.HTMLIssueRepository
	fileIssueRepository domain.FileIssueRepository
}

type GetLatestReportQuery struct {
	CourseID int64
}

type LatestReport struct {
	Report     *domain.Report
	HTMLIssues []*domain.HTMLIssue
	FileIssues []*domain.FileIssue
}

func NewGetLatestReportUseCase(
	reportRepository domain.ReportRepository,
	htmlIssueRepository domain.HTMLIssueRepository,
	fileIssueRepository domain.FileIssueRepository,
) *GetLatestReportUseCase {
	return &GetLatestReportUseCase{
		reportRepository: reportRepository, htmlIssueRepository: htmlIssueRepository,
		fileIssueRepository: fileIssueRepository,
	}
}

func (u *GetLatestReportUseCase) Execute(ctx context.Context, query GetLatestReportQuery) (LatestReport, error) {
	report, err := u.reportRepository.GetLatestCompletedByCourseID(ctx, query.CourseID)
	if err != nil {
		return LatestReport{}, err
	}
	if report == nil {
		return LatestReport{}, apperr.New(apperr.CodeNotFound, "No completed report was found for this course")
	}
	htmlIssues, err := u.htmlIssueRepository.GetByCourseID(ctx, query.CourseID)
	if err != nil {
		return LatestReport{}, err
	}
	fileIssues, err := u.fileIssueRepository.GetByCourseID(ctx, query.CourseID)
	if err != nil {
		return LatestReport{}, err
	}
	if htmlIssues == nil {
		htmlIssues = []*domain.HTMLIssue{}
	}
	if fileIssues == nil {
		fileIssues = []*domain.FileIssue{}
	}
	return LatestReport{Report: report, HTMLIssues: htmlIssues, FileIssues: fileIssues}, nil
}
