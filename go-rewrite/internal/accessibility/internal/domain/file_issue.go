package domain

import (
	"fmt"
	"time"

	"rewritetest/internal/shared/apperr"
)

type review struct {
	reviewerID int64
	reviewedOn time.Time
}

type FileIssue struct {
	id                int64
	fileID            int64
	replacementFileID *int64
	review            *review
	createdAt         time.Time
	updatedAt         time.Time
}

func NewFileIssue(fileID, reviewerID int64, reviewedOn time.Time) *FileIssue {
	return &FileIssue{
		fileID: fileID,
		review: &review{
			reviewerID: reviewerID,
			reviewedOn: reviewedOn,
		},
		createdAt: time.Now(),
		updatedAt: time.Now(),
	}
}

func RehydrateFileIssue(
	id int64,
	fileID int64,
	reviewerID *int64,
	reviewedOn *time.Time,
	replacementFileID *int64,
	createdAt time.Time,
	updatedAt time.Time,
) (*FileIssue, error) {
	fileIssue := &FileIssue{
		id:        id,
		fileID:    fileID,
		createdAt: createdAt,
		updatedAt: updatedAt,
	}

	if (reviewerID == nil) != (reviewedOn == nil) {
		return nil, apperr.Internal("ReviewerID and reviewedOn must either both be set or both be nil")
	}

	if reviewedOn != nil && reviewerID != nil {
		fileIssue.review = &review{
			reviewerID: *reviewerID,
			reviewedOn: *reviewedOn,
		}
	}
	if replacementFileID != nil {
		fileIssue.replacementFileID = replacementFileID
	}

	return fileIssue, nil
}

func (f *FileIssue) IsReviewed() bool {
	return f.review != nil
}

func (f *FileIssue) Review(reviewerID int64, reviewedOn time.Time) error {
	if f.IsReviewed() == true {
		return apperr.New(apperr.CodeInternal, "File issue has already been reviewed")
	} else {
		f.review = &review{
			reviewerID: reviewerID,
			reviewedOn: reviewedOn,
		}
		f.updatedAt = reviewedOn
	}
	return nil
}

func (f *FileIssue) Unreview() {
	f.review = nil
	f.replacementFileID = nil
	f.updatedAt = time.Now()
}

func (f *FileIssue) SetReplacementFileID(fileID int64) error {
	if fileID <= 0 {
		return apperr.Validation("Replacement file ID must be positive")
	}
	f.replacementFileID = &fileID
	f.updatedAt = time.Now()
	return nil
}

func (f *FileIssue) ReplacementFileID() (int64, bool) {
	if f.replacementFileID == nil {
		return 0, false
	}
	return *f.replacementFileID, true
}

func (f *FileIssue) ReviewedOn() (time.Time, error) {
	if f.review == nil {
		return time.Time{}, fmt.Errorf("Review is nil")
	}
	return f.review.reviewedOn, nil
}

func (f *FileIssue) ReviewerID() (int64, error) {
	if f.review == nil {
		return 0, fmt.Errorf("Review is nil")
	}
	return f.review.reviewerID, nil
}

func (f *FileIssue) UpdatedAt() time.Time {
	return f.updatedAt
}

func (f *FileIssue) CreatedAt() time.Time {
	return f.createdAt
}

func (f *FileIssue) ID() int64 {
	return f.id
}

func (f *FileIssue) FileID() int64 {
	return f.fileID
}

func (f *FileIssue) ReviewerIDValue() int64 {
	if f.review == nil {
		return 0
	}
	return f.review.reviewerID
}
func (f *FileIssue) ReviewedOnValue() time.Time {
	if f.review == nil {
		return time.Time{}
	}
	return f.review.reviewedOn
}
