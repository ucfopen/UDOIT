package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/accessibility/internal/infrastructure"
	"rewritetest/internal/lms"
	"rewritetest/internal/shared/auth"
)

type scanCourseDataServiceFunc func(context.Context, auth.Principal, int64, map[int64]map[string]any) (lms.CourseSynchronization, error)

func (f scanCourseDataServiceFunc) SynchronizeCourse(ctx context.Context, principal auth.Principal, courseID int64, snapshots map[int64]map[string]any) (lms.CourseSynchronization, error) {
	return f(ctx, principal, courseID, snapshots)
}

type scanCourseReferenceServiceFunc func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error)

func (f scanCourseReferenceServiceFunc) ResolveFileReferences(ctx context.Context, principal auth.Principal, courseID int64, references []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
	return f(ctx, principal, courseID, references)
}

type scanCourseFileReferenceRepository struct{ saved []*domain.FileReference }

func (r *scanCourseFileReferenceRepository) ReplaceForContentItems(_ context.Context, _ []int64, refs []*domain.FileReference) error {
	r.saved = append([]*domain.FileReference(nil), refs...)
	return nil
}

func (r *scanCourseFileReferenceRepository) GetByFileID(_ context.Context, fileID int64) ([]*domain.FileReference, error) {
	var result []*domain.FileReference
	for _, reference := range r.saved {
		if reference.FileID == fileID {
			result = append(result, reference)
		}
	}
	return result, nil
}

func (*scanCourseFileReferenceRepository) GetByContentItemID(context.Context, int64) ([]*domain.FileReference, error) {
	return nil, nil
}

type scanCourseScannerFunc func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error)

func (f scanCourseScannerFunc) ScanContent(ctx context.Context, items []domain.ScanItem) (domain.ScanContentResult, error) {
	return f(ctx, items)
}

type scanCourseFileIssueRepository struct {
	byFileID map[int64]*domain.FileIssue
}

func (scanCourseFileIssueRepository) SyncForCourse(context.Context, int64, []int64) error { return nil }

func (scanCourseFileIssueRepository) DeleteByFileID(context.Context, int64) error { return nil }

func (scanCourseFileIssueRepository) GetByID(context.Context, int64) (*domain.FileIssue, error) {
	return nil, nil
}

func (r scanCourseFileIssueRepository) GetByFileID(_ context.Context, fileID int64) (*domain.FileIssue, error) {
	return r.byFileID[fileID], nil
}

func (scanCourseFileIssueRepository) GetByCourseID(context.Context, int64) ([]*domain.FileIssue, error) {
	return nil, nil
}
func (scanCourseFileIssueRepository) Update(context.Context, *domain.FileIssue) error { return nil }

type scanCourseRepository struct {
	complete func(*domain.CourseScan) error
}

type scanCourseSnapshots struct {
	current map[int64]domain.ContentScanSnapshot
	saved   []domain.ContentScanSnapshot
}

func (r *scanCourseSnapshots) GetByCourseID(context.Context, int64) (map[int64]domain.ContentScanSnapshot, error) {
	if r.current == nil {
		return map[int64]domain.ContentScanSnapshot{}, nil
	}
	return r.current, nil
}

func (r *scanCourseSnapshots) GetByContentItemID(context.Context, int64) (domain.ContentScanSnapshot, bool, error) {
	return domain.ContentScanSnapshot{}, false, nil
}

func (r *scanCourseSnapshots) SaveMany(_ context.Context, snapshots []domain.ContentScanSnapshot) error {
	r.saved = append(r.saved, snapshots...)
	return nil
}

func (scanCourseRepository) Start(_ context.Context, scan *domain.CourseScan) (*domain.CourseScan, error) {
	scan.SetID(123)
	return scan, nil
}

func (r scanCourseRepository) Complete(_ context.Context, scan *domain.CourseScan) error {
	if r.complete != nil {
		return r.complete(scan)
	}
	return nil
}

func TestScanCourseSkipsScannerForMatchingHashAndRefreshesProviderSnapshot(t *testing.T) {
	html := "<p>unchanged</p>"
	previousScannedAt := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	snapshotRepository := &scanCourseSnapshots{current: map[int64]domain.ContentScanSnapshot{
		21: {ContentItemID: 21, ContentHash: hashContent(html), ProviderData: map[string]any{"version": "old"}, LastScannedAt: &previousScannedAt},
	}}
	scannerCalls := 0
	var gotProviderSnapshots map[int64]map[string]any
	issueRepository := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(context.Context, []int64) error { return nil },
		CreateManyFunc:        func(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) { return nil, nil },
		GetByCourseFunc:       func(context.Context, int64) ([]*domain.HTMLIssue, error) { return []*domain.HTMLIssue{}, nil },
	}
	useCase := NewScanCourseUseCase(
		issueRepository,
		scanCourseFileIssueRepository{},
		scanCourseDataServiceFunc(func(_ context.Context, _ auth.Principal, _ int64, snapshots map[int64]map[string]any) (lms.CourseSynchronization, error) {
			gotProviderSnapshots = snapshots
			return lms.CourseSynchronization{Contents: []lms.ScannableContent{{
				ID: 21, HTML: html, HTMLFetched: true, Snapshot: map[string]any{"version": "new"},
			}}}, nil
		}),
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			return nil, nil
		}),
		&scanCourseFileReferenceRepository{},
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			scannerCalls++
			return domain.ScanContentResult{}, nil
		}),
		scanCourseRepository{},
		scanCourseReportCreatorFunc(func(context.Context, CreateReportCommand) error { return nil }),
		snapshotRepository,
	)

	if _, err := useCase.Execute(context.Background(), auth.Principal{AgentID: 17}, 42); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if gotProviderSnapshots[21]["version"] != "old" {
		t.Fatalf("LMS received snapshots %v, want the prior provider snapshot", gotProviderSnapshots)
	}
	if scannerCalls != 0 {
		t.Fatalf("scanner called %d times for unchanged content, want none", scannerCalls)
	}
	if len(snapshotRepository.saved) != 1 || snapshotRepository.saved[0].ProviderData["version"] != "new" || snapshotRepository.saved[0].LastScannedAt == nil || !snapshotRepository.saved[0].LastScannedAt.Equal(previousScannedAt) {
		t.Fatalf("saved snapshot = %+v, want new provider data and original scan date", snapshotRepository.saved)
	}
}

func TestScanCourseReturnsAllPersistedIssues(t *testing.T) {
	oldIssue := domain.RehydrateHTMLIssue(3, 10, "old_rule", "/html/body/p", domain.IssueStatusActive, domain.IssueSeveritySuggestion, 0, time.Time{}, map[string]any{"message": "existing"}, time.Now(), time.Now())
	newIssue := domain.RehydrateHTMLIssue(4, 11, "new_rule", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, map[string]any{"message": "new"}, time.Now(), time.Now())
	fixedIssue := domain.RehydrateHTMLIssue(5, 11, "fixed_rule", "/html/body/a", domain.IssueStatusFixed, domain.IssueSeverityError, 17, time.Now(), map[string]any{"message": "fixed"}, time.Now(), time.Now())
	var deletedContentIDs []int64
	repository := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(_ context.Context, contentItemIDs []int64) error {
			deletedContentIDs = append(deletedContentIDs, contentItemIDs...)
			return nil
		},
		CreateManyFunc: func(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) {
			return []*domain.HTMLIssue{newIssue}, nil
		},
		GetByCourseFunc: func(_ context.Context, courseID int64) ([]*domain.HTMLIssue, error) {
			if courseID != 42 {
				t.Fatalf("unexpected course ID: %d", courseID)
			}
			return []*domain.HTMLIssue{oldIssue, newIssue, fixedIssue}, nil
		},
	}
	useCase := NewScanCourseUseCase(
		repository,
		scanCourseFileIssueRepository{},
		scanCourseDataServiceFunc(func(context.Context, auth.Principal, int64, map[int64]map[string]any) (lms.CourseSynchronization, error) {
			return lms.CourseSynchronization{Contents: []lms.ScannableContent{{ID: 11, HTML: "<img>", HTMLFetched: true}}}, nil
		}),
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			return nil, nil
		}),
		&scanCourseFileReferenceRepository{},
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			return domain.ScanContentResult{Issues: []domain.ScanResult{{
				ContentItemID: 11, ScanRule: "new_rule", ContentXPath: "/html/body/img",
				Severity: domain.IssueSeverityError, Details: map[string]any{"message": "new"},
			}}}, nil
		}),
		scanCourseRepository{},
		scanCourseReportCreatorFunc(func(_ context.Context, command CreateReportCommand) error {
			if command.CourseScanID != 123 || command.CourseID != 42 || command.UserID != 17 {
				t.Fatalf("unexpected report command: %+v", command)
			}
			return nil
		}),
		&scanCourseSnapshots{},
	)

	var stages []string
	result, err := useCase.ExecuteWithProgress(context.Background(), auth.Principal{AgentID: 17}, 42, func(stage string) {
		stages = append(stages, stage)
	})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(deletedContentIDs) != 1 || deletedContentIDs[0] != 11 {
		t.Fatalf("active issues deleted for content item IDs %v, want [11]", deletedContentIDs)
	}
	if len(result.Issues) != 3 || result.Issues[0] != oldIssue || result.Issues[1] != newIssue || result.Issues[2] != fixedIssue {
		t.Fatalf("expected active, newly scanned, and fixed issues in scan state, got %+v", result.Issues)
	}
	wantStages := []string{"synchronizing", "scanning", "saving"}
	if len(stages) != len(wantStages) {
		t.Fatalf("unexpected progress stages: %v", stages)
	}
	for i, want := range wantStages {
		if stages[i] != want {
			t.Fatalf("unexpected progress stages: %v", stages)
		}
	}
}

func int64Pointer(value int64) *int64 { return &value }

func TestScanCourseReturnsAllFilesAndTheirReferencesRegardlessOfReviewState(t *testing.T) {
	now := time.Now()
	replacementID := int64(55)
	issueRepository := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(context.Context, []int64) error { return nil },
		CreateManyFunc:        func(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) { return nil, nil },
		GetByCourseFunc:       func(context.Context, int64) ([]*domain.HTMLIssue, error) { return []*domain.HTMLIssue{}, nil },
	}
	references := &scanCourseFileReferenceRepository{}
	reviewerID := int64Pointer(17)
	reviewedIssue, err := domain.RehydrateFileIssue(1, 34, reviewerID, &now, &replacementID, now, now)
	if err != nil {
		t.Fatalf("RehydrateFileIssue returned error: %v", err)
	}
	useCase := NewScanCourseUseCase(
		issueRepository,
		scanCourseFileIssueRepository{byFileID: map[int64]*domain.FileIssue{34: reviewedIssue}},
		scanCourseDataServiceFunc(func(context.Context, auth.Principal, int64, map[int64]map[string]any) (lms.CourseSynchronization, error) {
			return lms.CourseSynchronization{
				Contents:       []lms.ScannableContent{{ID: 11, ExternalID: "page:welcome", HTMLFetched: true}},
				HierarchyNodes: []lms.HierarchyNode{{ExternalID: "module:9", Kind: "module", Title: "Week 1"}},
				ResourceMemberships: []lms.ResourceMembership{
					{ExternalID: "module-item:91", HierarchyExternalID: "module:9", ResourceKind: "content", ResourceExternalID: "page:welcome"},
					{ExternalID: "module-item:92", HierarchyExternalID: "module:9", ResourceKind: "file", ResourceExternalID: "file:34"},
					{ExternalID: "module-item:93", HierarchyExternalID: "module:9", ResourceKind: "file", ResourceExternalID: "file:34"},
				},
				Files: []lms.File{
					{ID: 34, CourseID: 42, ExternalID: "file:34", FileName: "original.pdf"},
					{ID: 55, CourseID: 42, IsReplacement: true, ExternalID: "file:55", FileName: "replacement.pdf"},
					{ID: 77, CourseID: 42, ExternalID: "file:77", FileName: "unused.pdf"},
				},
			}, nil
		}),
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			return []lms.ResolvedFileReference{
				{ContentItemID: 11, FileID: 34, XPath: "/html/body/a[1]"},
				{ContentItemID: 11, FileID: 34, XPath: "/html/body/a[2]"},
			}, nil
		}),
		references,
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			return domain.ScanContentResult{}, nil
		}),
		scanCourseRepository{},
		scanCourseReportCreatorFunc(func(context.Context, CreateReportCommand) error { return nil }),
		&scanCourseSnapshots{},
	)

	result, err := useCase.Execute(context.Background(), auth.Principal{AgentID: 17}, 42)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(result.Files) != 3 {
		t.Fatalf("got %d files, want all 3 LMS files: %+v", len(result.Files), result.Files)
	}
	if result.Files[0].ID != 34 || !result.Files[0].Reviewed || result.Files[0].ReplacementFileID == nil || *result.Files[0].ReplacementFileID != replacementID || len(result.Files[0].References) != 2 {
		t.Fatalf("reviewed/replaced original file missing status or references: %+v", result.Files[0])
	}
	if result.Files[1].ID != 55 || !result.Files[1].IsReplacement || len(result.Files[1].References) != 0 {
		t.Fatalf("replacement file should be present with an empty reference list: %+v", result.Files[1])
	}
	if result.Files[2].ID != 77 || result.Files[2].Reviewed || len(result.Files[2].References) != 0 {
		t.Fatalf("unreviewed unreferenced file should be present: %+v", result.Files[2])
	}
	if len(result.HierarchyNodes) != 1 || result.HierarchyNodes[0].ExternalID != "module:9" {
		t.Fatalf("hierarchy nodes = %+v, want module:9", result.HierarchyNodes)
	}
	if len(result.ResourceMemberships) != 3 {
		t.Fatalf("resource memberships = %+v, want three resolved placements including duplicate file placements", result.ResourceMemberships)
	}
	if result.ResourceMemberships[0].ResourceID != 11 || result.ResourceMemberships[1].ResourceID != 34 || result.ResourceMemberships[2].ResourceID != 34 {
		t.Fatalf("membership local IDs = %+v, want content 11 and file IDs 34, 34", result.ResourceMemberships)
	}
}

func TestScanCourseDoesNotCompleteWhenReportCreationFails(t *testing.T) {
	reportErr := errors.New("report storage failed")
	completed := false
	issueRepository := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(context.Context, []int64) error { return nil },
		CreateManyFunc:        func(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) { return nil, nil },
		GetByCourseFunc:       func(context.Context, int64) ([]*domain.HTMLIssue, error) { return nil, nil },
	}
	useCase := NewScanCourseUseCase(
		issueRepository,
		scanCourseFileIssueRepository{},
		scanCourseDataServiceFunc(func(context.Context, auth.Principal, int64, map[int64]map[string]any) (lms.CourseSynchronization, error) {
			return lms.CourseSynchronization{}, nil
		}),
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			return nil, nil
		}),
		&scanCourseFileReferenceRepository{},
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			return domain.ScanContentResult{}, nil
		}),
		scanCourseRepository{complete: func(*domain.CourseScan) error {
			completed = true
			return nil
		}},
		scanCourseReportCreatorFunc(func(_ context.Context, command CreateReportCommand) error {
			if command.CourseScanID != 123 {
				t.Fatalf("report was not linked to persisted scan: %+v", command)
			}
			return reportErr
		}),
		&scanCourseSnapshots{},
	)

	if _, err := useCase.Execute(context.Background(), auth.Principal{AgentID: 17}, 42); !errors.Is(err, reportErr) {
		t.Fatalf("Execute error = %v, want report error", err)
	}
	if completed {
		t.Fatal("scan was marked complete after report creation failed")
	}
}

type scanCourseReportCreatorFunc func(context.Context, CreateReportCommand) error

func (f scanCourseReportCreatorFunc) Execute(ctx context.Context, command CreateReportCommand) error {
	return f(ctx, command)
}
