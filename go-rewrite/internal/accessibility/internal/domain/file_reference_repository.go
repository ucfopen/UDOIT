package domain

import "context"

type FileReferenceRepository interface {
	ReplaceForContentItems(context.Context, []int64, []*FileReference) error
	GetByFileID(context.Context, int64) ([]*FileReference, error)
	GetByContentItemID(context.Context, int64) ([]*FileReference, error)
}
