package infrastructure

import (
	"context"
	"database/sql"
	"encoding/json"

	"rewritetest/internal/accessibility/internal/domain"
	accessibilitysqlc "rewritetest/internal/accessibility/internal/infrastructure/sqlc"
)

type MySQLReportRepository struct {
	db      *sql.DB
	queries *accessibilitysqlc.Queries
}

func NewMySQLReportRepository(db *sql.DB) *MySQLReportRepository {
	return &MySQLReportRepository{db: db, queries: accessibilitysqlc.New(db)}
}

func (r *MySQLReportRepository) Create(ctx context.Context, report *domain.Report) (*domain.Report, error) {
	scanRules, err := json.Marshal(report.ScanRules())
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	queries := r.queries.WithTx(tx)
	result, err := queries.CreateReport(ctx, accessibilitysqlc.CreateReportParams{
		CourseID:     uint64(report.CourseID()),
		CourseScanID: sql.NullInt64{Int64: report.CourseScanID(), Valid: report.CourseScanID() > 0},
		ErrorCount:   uint32(report.ErrorCount()), SuggestionCount: uint32(report.SuggestionCount()), FileCount: uint32(report.FileCount()),
		ItemsScanned: uint32(report.ItemsScanned()), ScanRules: scanRules,
		FilesTotal: uint32(report.FilesTotal()), FilesReviewed: uint32(report.FilesReviewed()), FilesPendingReview: uint32(report.FilesPendingReview()),
		ScannerVersion: sql.NullString{String: report.ScannerVersion(), Valid: report.ScannerVersion() != ""},
		ScannedBy:      uint64(report.ScannedBy()), ContentFixed: uint64(report.ContentFixed()), ContentResolved: uint64(report.ContentResolved()),
	})
	if err != nil {
		return nil, err
	}
	insertedID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	report.SetID(insertedID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return report, nil
}

func (r *MySQLReportRepository) GetHistoryByCourseID(ctx context.Context, courseID int64) ([]*domain.Report, error) {
	rows, err := r.queries.GetReportHistoryByCourseID(ctx, uint64(courseID))
	if err != nil {
		return nil, err
	}
	reports := make([]*domain.Report, 0, len(rows))
	for _, row := range rows {
		report, err := r.reportFromRow(accessibilitysqlc.Report{
			ID: row.ID, CourseID: row.CourseID, CourseScanID: row.CourseScanID,
			ErrorCount: row.ErrorCount, SuggestionCount: row.SuggestionCount, FileCount: row.FileCount,
			ItemsScanned: row.ItemsScanned, ScanRules: row.ScanRules,
			FilesTotal: row.FilesTotal, FilesReviewed: row.FilesReviewed, FilesPendingReview: row.FilesPendingReview,
			ScannerVersion: row.ScannerVersion, ScannedBy: row.ScannedBy, ContentFixed: row.ContentFixed,
			ContentResolved: row.ContentResolved, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		if err != nil {
			return nil, err
		}
		reports = append(reports, report)
	}
	return reports, nil
}

func (r *MySQLReportRepository) reportFromRow(row accessibilitysqlc.Report) (*domain.Report, error) {
	var courseScanID int64
	if row.CourseScanID.Valid {
		courseScanID = row.CourseScanID.Int64
	}
	scanRules := map[string]int{}
	if len(row.ScanRules) != 0 {
		if err := json.Unmarshal(row.ScanRules, &scanRules); err != nil {
			return nil, err
		}
	}
	return domain.RehydrateReportSummary(int64(row.ID), int64(row.CourseID), courseScanID,
		int(row.ErrorCount), int(row.SuggestionCount), int(row.FileCount), int(row.ItemsScanned), scanRules,
		int(row.FilesTotal), int(row.FilesReviewed), int(row.FilesPendingReview), row.ScannerVersion.String,
		int64(row.ScannedBy), int(row.ContentFixed), int(row.ContentResolved), row.CreatedAt, row.UpdatedAt), nil
}

var _ domain.ReportRepository = (*MySQLReportRepository)(nil)
