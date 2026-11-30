package infrastructure

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	accessibilitysqlc "rewritetest/internal/accessibility/internal/infrastructure/sqlc"
)

type MySQLContentScanSnapshotRepository struct {
	queries *accessibilitysqlc.Queries
	db      *sql.DB
}

func NewMySQLContentScanSnapshotRepository(db *sql.DB) *MySQLContentScanSnapshotRepository {
	return &MySQLContentScanSnapshotRepository{db: db, queries: accessibilitysqlc.New(db)}
}

func (r *MySQLContentScanSnapshotRepository) GetByCourseID(ctx context.Context, courseID int64) (map[int64]domain.ContentScanSnapshot, error) {
	rows, err := r.queries.GetContentScanSnapshotsByCourseID(ctx, uint64(courseID))
	if err != nil {
		return nil, err
	}
	snapshots := make(map[int64]domain.ContentScanSnapshot, len(rows))
	for _, row := range rows {
		snapshot, err := domainSnapshotFromCourseRow(row)
		if err != nil {
			return nil, err
		}
		snapshots[snapshot.ContentItemID] = snapshot
	}
	return snapshots, nil
}

func (r *MySQLContentScanSnapshotRepository) GetByContentItemID(ctx context.Context, contentItemID int64) (domain.ContentScanSnapshot, bool, error) {
	row, err := r.queries.GetContentScanSnapshotByContentItemID(ctx, uint64(contentItemID))
	if err == sql.ErrNoRows {
		return domain.ContentScanSnapshot{}, false, nil
	}
	if err != nil {
		return domain.ContentScanSnapshot{}, false, err
	}
	snapshot, err := domainSnapshotFromItemRow(row)
	if err != nil {
		return domain.ContentScanSnapshot{}, false, err
	}
	return snapshot, true, nil
}

func (r *MySQLContentScanSnapshotRepository) SaveMany(ctx context.Context, snapshots []domain.ContentScanSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	queries := r.queries.WithTx(tx)
	for _, snapshot := range snapshots {
		providerData, err := json.Marshal(snapshot.ProviderData)
		if err != nil {
			return err
		}
		if err := queries.UpsertContentScanSnapshot(ctx, accessibilitysqlc.UpsertContentScanSnapshotParams{
			ContentItemID:    uint64(snapshot.ContentItemID),
			ContentHash:      snapshot.ContentHash,
			ProviderSnapshot: providerData,
			LastScannedAt:    nullableTime(snapshot.LastScannedAt),
		}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func domainSnapshotFromCourseRow(row accessibilitysqlc.GetContentScanSnapshotsByCourseIDRow) (domain.ContentScanSnapshot, error) {
	return parseContentScanSnapshot(uint64(row.ContentItemID), row.ContentHash, row.ProviderSnapshot, row.LastScannedAt)
}

func domainSnapshotFromItemRow(row accessibilitysqlc.GetContentScanSnapshotByContentItemIDRow) (domain.ContentScanSnapshot, error) {
	return parseContentScanSnapshot(uint64(row.ContentItemID), row.ContentHash, row.ProviderSnapshot, row.LastScannedAt)
}

func parseContentScanSnapshot(id uint64, hash string, providerData []byte, lastScannedAt sql.NullTime) (domain.ContentScanSnapshot, error) {
	var snapshot domain.ContentScanSnapshot
	snapshot.ContentItemID = int64(id)
	snapshot.ContentHash = hash
	if err := json.Unmarshal(providerData, &snapshot.ProviderData); err != nil {
		return domain.ContentScanSnapshot{}, err
	}
	if lastScannedAt.Valid {
		snapshot.LastScannedAt = &lastScannedAt.Time
	}
	return snapshot, nil
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

var _ domain.ContentScanSnapshotRepository = (*MySQLContentScanSnapshotRepository)(nil)
