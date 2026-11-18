package domain

import "context"

type HTMLIssueRepository interface {
	DeleteActiveByContentItemIDs(ctx context.Context, contentItemIDs []int64) error
	CreateMany(ctx context.Context, issues []*HTMLIssue) ([]*HTMLIssue, error)
	GetByCourseID(ctx context.Context, courseID int64) ([]*HTMLIssue, error)
	GetByContentItemID(ctx context.Context, contentItemID int64) ([]*HTMLIssue, error)
	GetByID(ctx context.Context, id int64) (*HTMLIssue, error)
	Update(ctx context.Context, issue *HTMLIssue) error
}
