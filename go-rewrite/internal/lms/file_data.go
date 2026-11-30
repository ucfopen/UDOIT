package lms

import (
	"context"
	"time"

	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/lms/internal/record"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/shared/auth"
)

// File is a persisted LMS file record.
type File struct {
	ID             int64
	CourseID       int64
	IsReplacement  bool
	ReplacesFileID *int64
	FileName       string
	FileType       string
	UpdatedAt      time.Time
	FileSize       int64
	DownloadURL    string
	ExternalID     string
	ExternalData   map[string]any
}

// FileSyncInput describes provider file data to persist for a course.
type FileSyncInput struct {
	IsReplacement  bool
	ReplacesFileID *int64
	FileName       string
	FileType       string
	UpdatedAt      time.Time
	FileSize       int64
	DownloadURL    string
	ExternalID     string
	ExternalData   map[string]any
}

func (m *Service) SyncFilesForCourse(ctx context.Context, courseID int64, files []FileSyncInput) error {
	records := make([]record.FileSync, len(files))
	for i, file := range files {
		records[i] = record.FileSync{
			IsReplacement:  file.IsReplacement,
			ReplacesFileID: file.ReplacesFileID,
			FileName:       file.FileName, FileType: file.FileType,
			UpdatedAt: file.UpdatedAt, FileSize: file.FileSize,
			DownloadURL: file.DownloadURL, ExternalID: file.ExternalID, ExternalData: file.ExternalData,
		}
	}
	return m.store.SyncFiles(ctx, courseID, records)
}

func (m *Service) GetFilesByCourse(ctx context.Context, courseID int64) ([]File, error) {
	files, err := m.store.FilesByCourse(ctx, courseID)
	if err != nil {
		return nil, err
	}
	result := make([]File, len(files))
	for i, file := range files {
		result[i] = fileFromRecord(file)
	}
	return result, nil
}

func (m *Service) GetFile(ctx context.Context, fileID int64) (File, error) {
	file, found, err := m.store.FileByID(ctx, fileID)
	if err != nil {
		return File{}, err
	}
	if !found {
		return File{}, apperr.New(apperr.CodeNotFound, "The requested file was not found.")
	}
	return fileFromRecord(file), nil
}

func (m *Service) RevertFileReplacement(ctx context.Context, principal auth.Principal, course Course, replacement, original File) error {
	if course.TenantID != principal.TenantID || replacement.CourseID != course.ID || original.CourseID != course.ID {
		return apperr.New(apperr.CodeNotFound, "File replacement not found")
	}
	if replacement.ID == original.ID || !replacement.IsReplacement || original.IsReplacement || replacement.ReplacesFileID == nil || *replacement.ReplacesFileID != original.ID {
		return apperr.New(apperr.CodeNotFound, "File replacement not found")
	}
	providerAdapter, err := m.providerForTenant(ctx, principal.TenantID)
	if err != nil {
		return err
	}
	return providerAdapter.RevertFileReplacement(ctx, principal.AgentID,
		provider.Course{ID: course.ID, ExternalID: course.ExternalID, ExternalData: course.ExternalData},
		toProviderFile(replacement), toProviderFile(original),
	)
}

func toProviderFile(file File) provider.File {
	return provider.File{
		FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt,
		FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID,
		ExternalData: file.ExternalData,
	}
}

func (m *Service) CreateReplacementFile(ctx context.Context, courseID, originalFileID int64, uploaded UploadedFile) (File, error) {
	if uploaded.ExternalID == "" {
		return File{}, apperr.Internal("Replacement upload has no external file ID")
	}
	if originalFileID <= 0 {
		return File{}, apperr.Validation("A valid original file ID is required")
	}
	originalFile, found, err := m.store.FileByID(ctx, originalFileID)
	if err != nil {
		return File{}, err
	}
	if !found || originalFile.CourseID != courseID {
		return File{}, apperr.New(apperr.CodeNotFound, "Original file not found")
	}
	replacesFileID := originalFileID
	// SyncFiles upserts without returning the persisted row, so look it up by LMS external ID.
	findReplacementFile := func() (File, bool, error) {
		files, err := m.store.FilesByCourse(ctx, courseID)
		if err != nil {
			return File{}, false, err
		}
		for _, existing := range files {
			if existing.ExternalID == uploaded.ExternalID {
				if existing.ReplacesFileID == nil || *existing.ReplacesFileID != originalFileID {
					return File{}, false, apperr.Validation("Uploaded file is linked to a different original file")
				}
				return fileFromRecord(existing), true, nil
			}
		}
		return File{}, false, nil
	}
	if err := m.store.SyncFiles(ctx, courseID, []record.FileSync{{
		IsReplacement:  true,
		ReplacesFileID: &replacesFileID,
		FileName:       uploaded.FileName, FileType: uploaded.FileType, UpdatedAt: uploaded.UpdatedAt,
		FileSize: uploaded.FileSize, DownloadURL: uploaded.DownloadURL,
		ExternalID: uploaded.ExternalID, ExternalData: uploaded.ExternalData,
	}}); err != nil {
		return File{}, err
	}
	if replacement, found, err := findReplacementFile(); err != nil || found {
		return replacement, err
	}
	return File{}, apperr.Internal("Replacement file was not returned after persistence")
}

func (m *Service) UpdateFile(ctx context.Context, file File) error {
	return m.store.UpdateFile(ctx, record.File{
		ID: file.ID, CourseID: file.CourseID, IsReplacement: file.IsReplacement, ReplacesFileID: file.ReplacesFileID, FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt,
		FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID, ExternalData: file.ExternalData,
	})
}

func fileFromRecord(file record.File) File {
	return File{
		ID: file.ID, CourseID: file.CourseID, IsReplacement: file.IsReplacement, ReplacesFileID: file.ReplacesFileID, FileName: file.FileName, FileType: file.FileType,
		UpdatedAt: file.UpdatedAt, FileSize: file.FileSize, DownloadURL: file.DownloadURL,
		ExternalID: file.ExternalID, ExternalData: file.ExternalData,
	}
}
