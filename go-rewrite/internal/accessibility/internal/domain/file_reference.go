package domain

// FileReference records a scanned HTML reference for UI display. It is not the
// source of truth for replacing every LMS instance; providers traverse LMS
// content directly when applying replacements or reverts.
type FileReference struct {
	ContentItemID int64
	FileID        int64
	XPath         string
}

func NewFileReference(contentItemID, fileID int64, xpath string) *FileReference {
	return &FileReference{
		ContentItemID: contentItemID,
		FileID:        fileID,
		XPath:         xpath,
	}
}
