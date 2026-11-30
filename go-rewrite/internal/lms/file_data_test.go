package lms_test

import (
	"context"
	"testing"

	"rewritetest/internal/lms"
	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/lms/internal/storage"
)

func TestCreateReplacementFileRetainsOriginalLinkAcrossSync(t *testing.T) {
	store := storage.NewMapMockStore()
	service, err := lms.NewService(lms.Config{
		Store:        store,
		AuthAttempts: &storage.MockRepositories{},
		ProviderFactories: map[string]provider.Factory{
			"test": func(map[string]any, string, provider.CredentialRepository, provider.AuthAttemptRepository) (provider.Provider, error) {
				return nil, nil
			},
		},
	})
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}

	if err := service.SyncFilesForCourse(context.Background(), 12, []lms.FileSyncInput{{
		FileName: "original.pdf", ExternalID: "file:34",
	}}); err != nil {
		t.Fatalf("SyncFilesForCourse original returned error: %v", err)
	}
	originals, err := service.GetFilesByCourse(context.Background(), 12)
	if err != nil {
		t.Fatalf("GetFilesByCourse original returned error: %v", err)
	}
	originalFileID := originals[0].ID
	replacement, err := service.CreateReplacementFile(context.Background(), 12, originalFileID, lms.UploadedFile{
		FileName: "accessible.pdf", ExternalID: "file:55",
	})
	if err != nil {
		t.Fatalf("CreateReplacementFile returned error: %v", err)
	}
	if !replacement.IsReplacement {
		t.Fatalf("replacement marker was not set: %+v", replacement)
	}
	if replacement.ReplacesFileID == nil || *replacement.ReplacesFileID != originalFileID {
		t.Fatalf("replacement source link was not set: %+v", replacement)
	}

	if err = service.SyncFilesForCourse(context.Background(), 12, []lms.FileSyncInput{{
		FileName: "accessible.pdf", ExternalID: "file:55",
	}}); err != nil {
		t.Fatalf("SyncFilesForCourse returned error: %v", err)
	}
	files, err := service.GetFilesByCourse(context.Background(), 12)
	if err != nil {
		t.Fatalf("GetFilesByCourse returned error: %v", err)
	}
	var syncedReplacement *lms.File
	for i := range files {
		if files[i].ExternalID == "file:55" {
			syncedReplacement = &files[i]
		}
	}
	if syncedReplacement == nil || !syncedReplacement.IsReplacement {
		t.Fatalf("replacement marker should survive LMS sync, got %+v", files)
	}
	if syncedReplacement.ReplacesFileID == nil || *syncedReplacement.ReplacesFileID != originalFileID {
		t.Fatalf("replacement source link should survive LMS sync, got %+v", syncedReplacement)
	}
}
