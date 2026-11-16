package domain

import "context"

type ReportRepository interface {
	Create(ctx context.Context, report *Report) (*Report, error)
	GetHistoryByCourseID(ctx context.Context, courseID int64) ([]*Report, error)
}
