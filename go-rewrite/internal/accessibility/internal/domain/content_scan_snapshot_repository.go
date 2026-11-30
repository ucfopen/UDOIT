package domain

import "context"

type ContentScanSnapshotRepository interface {
	GetByCourseID(ctx context.Context, courseID int64) (map[int64]ContentScanSnapshot, error)
	GetByContentItemID(ctx context.Context, contentItemID int64) (ContentScanSnapshot, bool, error)
	SaveMany(ctx context.Context, snapshots []ContentScanSnapshot) error
}
