package application

import (
	"context"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/shared/apperr"
)

type CreateReportUseCase struct {
	reportRepository    domain.ReportRepository
	issueRepository     domain.HTMLIssueRepository
	fileIssueRepository domain.FileIssueRepository
}

func NewCreateReportUseCase(reportRepository domain.ReportRepository, issueRepository domain.HTMLIssueRepository, fileIssueRepository domain.FileIssueRepository) *CreateReportUseCase {
	return &CreateReportUseCase{
		reportRepository:    reportRepository,
		issueRepository:     issueRepository,
		fileIssueRepository: fileIssueRepository,
	}
}

type CreateReportCommand struct {
	UserID         int64
	CourseID       int64
	CourseScanID   int64
	ItemsScanned   int
	ScanRules      map[string]int
	ScannerVersion string
}

func (u *CreateReportUseCase) Execute(ctx context.Context, cmd CreateReportCommand) error {
	// TODO: add user-based authoriza\ion
	if cmd.CourseScanID <= 0 {
		return apperr.Validation("A persisted course scan ID is required to create a report")
	}

	issues, err := u.issueRepository.GetByCourseID(ctx, cmd.CourseID)
	if err != nil {
		return err
	}

	var errorCount, suggestionCount, fixedCount, resolvedCount int

	for _, issue := range issues {
		switch issue.Status() {
		case domain.IssueStatusFixed:
			fixedCount++
		case domain.IssueStatusMarkedAsReviewed:
			resolvedCount++
		case domain.IssueStatusActive:
			if issue.Severity() == domain.IssueSeverityError {
				errorCount++
			} else {
				suggestionCount++
			}
		}
	}
	fileIssues, err := u.fileIssueRepository.GetByCourseID(ctx, cmd.CourseID)
	if err != nil {
		return err
	}
	filesReviewed, filesPending := 0, 0
	for _, issue := range fileIssues {
		if issue.IsReviewed() {
			filesReviewed++
		} else {
			filesPending++
		}
	}
	filesTotal := len(fileIssues)
	fileCount := filesTotal

	report := domain.NewReport(
		cmd.CourseID,
		cmd.CourseScanID,
		errorCount,
		suggestionCount,
		fileCount,
		cmd.ItemsScanned,
		cmd.ScanRules,
		filesTotal,
		filesReviewed,
		filesPending,
		cmd.ScannerVersion,
		cmd.UserID,
		fixedCount,
		resolvedCount,
	)
	_, err = u.reportRepository.Create(ctx, report)
	if err != nil {
		return err
	}

	return nil
}
