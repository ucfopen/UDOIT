package infrastructure

import (
	"context"
	"database/sql"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	accessibilitysqlc "rewritetest/internal/accessibility/internal/infrastructure/sqlc"
)

type MySQLFileIssueRepository struct {
	db      *sql.DB
	queries *accessibilitysqlc.Queries
}

func NewMySQLFileIssueRepository(db *sql.DB) *MySQLFileIssueRepository {
	return &MySQLFileIssueRepository{
		db:      db,
		queries: accessibilitysqlc.New(db),
	}
}

func (r *MySQLFileIssueRepository) SyncForCourse(ctx context.Context, courseID int64, fileIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	queries := r.queries.WithTx(tx)
	existingFileIDs, err := queries.GetFileIssueFileIDsByCourseID(ctx, uint64(courseID))
	if err != nil {
		return err
	}

	currentFileIDs := make(map[int64]struct{}, len(fileIDs))
	for _, fileID := range fileIDs {
		currentFileIDs[fileID] = struct{}{}
		if err := queries.UpsertFileIssueForCourseFile(ctx, accessibilitysqlc.UpsertFileIssueForCourseFileParams{
			FileID:   uint64(fileID),
			CourseID: uint64(courseID),
		}); err != nil {
			return err
		}
	}
	for _, fileID := range existingFileIDs {
		if _, stillInCourse := currentFileIDs[int64(fileID)]; stillInCourse {
			continue
		}
		if err := queries.DeleteFileIssueByFileID(ctx, fileID); err != nil {
			return err
		}
	}
	if err := queries.DeleteReplacementFileIssuesByCourseID(ctx, uint64(courseID)); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *MySQLFileIssueRepository) DeleteByFileID(ctx context.Context, fileID int64) error {
	return r.queries.DeleteFileIssueByFileID(ctx, uint64(fileID))
}

func (r *MySQLFileIssueRepository) GetByID(ctx context.Context, ID int64) (*domain.FileIssue, error) {
	issue, err := r.queries.GetFileIssueByID(ctx, uint64(ID))
	if err != nil {
		return nil, err
	}

	var reviewerID *int64
	var reviewedOn *time.Time
	var replacementFileID *int64

	if issue.ReviewerID.Valid {
		reviewerID = &issue.ReviewerID.Int64
	}
	if issue.ReviewedOn.Valid {
		reviewedOn = &issue.ReviewedOn.Time
	}
	if issue.ReplacementFileID.Valid {
		replacementFileID = &issue.ReplacementFileID.Int64
	}

	rehydratedFileIssue, err := domain.RehydrateFileIssue(
		int64(issue.ID),
		int64(issue.FileID),
		reviewerID,
		reviewedOn,
		replacementFileID,
		issue.CreatedAt,
		issue.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return rehydratedFileIssue, nil
}

func (r *MySQLFileIssueRepository) GetByFileID(ctx context.Context, fileID int64) (*domain.FileIssue, error) {
	issue, err := r.queries.GetFileIssueByFileID(ctx, uint64(fileID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	var reviewerID *int64
	var reviewedOn *time.Time
	var replacementFileID *int64
	if issue.ReviewerID.Valid {
		reviewerID = &issue.ReviewerID.Int64
	}
	if issue.ReviewedOn.Valid {
		reviewedOn = &issue.ReviewedOn.Time
	}
	if issue.ReplacementFileID.Valid {
		replacementFileID = &issue.ReplacementFileID.Int64
	}
	return domain.RehydrateFileIssue(int64(issue.ID), int64(issue.FileID), reviewerID, reviewedOn, replacementFileID, issue.CreatedAt, issue.UpdatedAt)
}

func (r *MySQLFileIssueRepository) GetByCourseID(ctx context.Context, courseID int64) ([]*domain.FileIssue, error) {
	rows, err := r.queries.GetFileIssuesByCourseIDForDashboard(ctx, uint64(courseID))
	if err != nil {
		return nil, err
	}
	issues := make([]*domain.FileIssue, 0, len(rows))
	for _, row := range rows {
		var reviewerID *int64
		var reviewedOn *time.Time
		var replacementFileID *int64
		if row.ReviewerID.Valid {
			reviewerID = &row.ReviewerID.Int64
		}
		if row.ReviewedOn.Valid {
			reviewedOn = &row.ReviewedOn.Time
		}
		if row.ReplacementFileID.Valid {
			replacementFileID = &row.ReplacementFileID.Int64
		}
		issue, err := domain.RehydrateFileIssue(int64(row.ID), int64(row.FileID), reviewerID, reviewedOn, replacementFileID, row.CreatedAt, row.UpdatedAt)
		if err != nil {
			return nil, err
		}
		issues = append(issues, issue)
	}
	return issues, nil
}

func (r *MySQLFileIssueRepository) Update(ctx context.Context, issue *domain.FileIssue) error {
	reviewerID := sql.NullInt64{}
	reviewedOn := sql.NullTime{}
	replacementFileID := sql.NullInt64{}
	if issue.IsReviewed() {
		reviewerID = sql.NullInt64{Int64: issue.ReviewerIDValue(), Valid: true}
		reviewedOn = sql.NullTime{Time: issue.ReviewedOnValue(), Valid: true}
	}
	if fileID, exists := issue.ReplacementFileID(); exists {
		replacementFileID = sql.NullInt64{Int64: fileID, Valid: true}
	}
	return r.queries.MarkFileReviewed(
		ctx,
		accessibilitysqlc.MarkFileReviewedParams{
			ID:                uint64(issue.ID()),
			ReviewerID:        reviewerID,
			ReviewedOn:        reviewedOn,
			ReplacementFileID: replacementFileID,
			UpdatedAt:         issue.UpdatedAt(),
		},
	)
}

var _ domain.FileIssueRepository = (*MySQLFileIssueRepository)(nil)
