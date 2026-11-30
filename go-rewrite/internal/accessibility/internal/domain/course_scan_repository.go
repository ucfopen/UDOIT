package domain

import (
	"context"
)

type CourseScanRepository interface {
	Start(ctx context.Context, scan *CourseScan) (*CourseScan, error)
	Complete(ctx context.Context, scan *CourseScan) error
}
