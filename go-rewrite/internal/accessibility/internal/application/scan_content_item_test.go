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

type scanContentItemRefresher struct {
	fetch func(context.Context, auth.Principal, int64, map[string]any) (lms.RefreshedContentItem, error)
}

func (r scanContentItemRefresher) FetchContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64, snapshot map[string]any) (lms.RefreshedContentItem, error) {
	return r.fetch(ctx, principal, contentItemID, snapshot)
}

type scanContentSnapshotRepository struct {
	current domain.ContentScanSnapshot
	exists  bool
	saved   []domain.ContentScanSnapshot
}

func (r *scanContentSnapshotRepository) GetByCourseID(context.Context, int64) (map[int64]domain.ContentScanSnapshot, error) {
	return map[int64]domain.ContentScanSnapshot{}, nil
}

func (r *scanContentSnapshotRepository) GetByContentItemID(context.Context, int64) (domain.ContentScanSnapshot, bool, error) {
	return r.current, r.exists, nil
}

func (r *scanContentSnapshotRepository) SaveMany(_ context.Context, snapshots []domain.ContentScanSnapshot) error {
	r.saved = append(r.saved, snapshots...)
	return nil
}

type scanContentFileReferenceRepository struct{ saved []*domain.FileReference }

func (r *scanContentFileReferenceRepository) ReplaceForContentItems(_ context.Context, _ []int64, refs []*domain.FileReference) error {
	r.saved = append([]*domain.FileReference(nil), refs...)
	return nil
}

func (*scanContentFileReferenceRepository) GetByFileID(context.Context, int64) ([]*domain.FileReference, error) {
	return nil, nil
}

func (*scanContentFileReferenceRepository) GetByContentItemID(context.Context, int64) ([]*domain.FileReference, error) {
	return nil, nil
}

func TestScanContentItemPersistsSnapshotAfterSuccessfulScan(t *testing.T) {
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	fixedIssue := domain.RehydrateHTMLIssue(5, 12, "fixed_rule", "/html/body/a", domain.IssueStatusFixed, domain.IssueSeverityError, 17, time.Now(), nil, time.Now(), time.Now())
	newIssue := domain.NewHTMLIssue(12, "new_rule", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, map[string]any{"reason": "missing alt"})
	var deletedContentIDs []int64
	var createdIssues []*domain.HTMLIssue
	var scanItems []domain.ScanItem
	var resolvedReferenceInputs []lms.FileReferenceInput
	fileReferenceRepository := &scanContentFileReferenceRepository{}
	var passedSnapshot map[string]any
	snapshotRepository := &scanContentSnapshotRepository{
		current: domain.ContentScanSnapshot{ContentItemID: 12, ContentHash: "old", ProviderData: map[string]any{"version": "old"}},
		exists:  true,
	}
	repo := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(_ context.Context, ids []int64) error {
			deletedContentIDs = append(deletedContentIDs, ids...)
			return nil
		},
		CreateManyFunc: func(_ context.Context, issues []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) {
			createdIssues = issues
			return issues, nil
		},
		GetByContentItemFunc: func(_ context.Context, contentItemID int64) ([]*domain.HTMLIssue, error) {
			if contentItemID != 12 {
				t.Fatalf("queried content item %d, want 12", contentItemID)
			}
			return []*domain.HTMLIssue{fixedIssue, newIssue}, nil
		},
	}
	useCase := NewScanContentItemUseCase(
		repo,
		scanContentItemRefresher{fetch: func(_ context.Context, gotPrincipal auth.Principal, contentItemID int64, snapshot map[string]any) (lms.RefreshedContentItem, error) {
			if gotPrincipal != principal || contentItemID != 12 {
				t.Fatalf("unexpected fetch principal=%+v contentItemID=%d", gotPrincipal, contentItemID)
			}
			passedSnapshot = snapshot
			return lms.RefreshedContentItem{CourseID: 42, HTML: "<main><img src='x'></main>", HTMLFetched: true, Snapshot: map[string]any{"version": "new"}}, nil
		}},
		scanCourseReferenceServiceFunc(func(_ context.Context, gotPrincipal auth.Principal, courseID int64, references []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			if gotPrincipal != principal || courseID != 42 {
				t.Fatalf("unexpected reference resolution context principal=%+v course=%d", gotPrincipal, courseID)
			}
			resolvedReferenceInputs = references
			return []lms.ResolvedFileReference{{ContentItemID: 12, FileID: 90, XPath: references[0].XPath}}, nil
		}),
		fileReferenceRepository,
		scanCourseScannerFunc(func(_ context.Context, items []domain.ScanItem) (domain.ScanContentResult, error) {
			scanItems = items
			return domain.ScanContentResult{
				Issues: []domain.ScanResult{{
					ContentItemID: 12, ScanRule: "new_rule", ContentXPath: "/html/body/img",
					Severity: domain.IssueSeverityError, Details: map[string]any{"reason": "missing alt"},
				}},
				References: []domain.ExtractedReference{{
					ContentItemID: 12, Kind: "file", TagName: "img", Attribute: "src", Value: "x", XPath: "/html/body/img",
				}},
			}, nil
		}),
		snapshotRepository,
	)

	issues, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: principal, ContentItemID: 12})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if passedSnapshot["version"] != "old" {
		t.Fatalf("fetch received snapshot %v, want saved provider snapshot", passedSnapshot)
	}
	if len(scanItems) != 1 || scanItems[0].ContentItemID != 12 || scanItems[0].HTML != "<main><img src='x'></main>" {
		t.Fatalf("scanner items = %+v, want exactly refreshed item 12", scanItems)
	}
	if len(snapshotRepository.saved) != 1 || snapshotRepository.saved[0].ProviderData["version"] != "new" || snapshotRepository.saved[0].ContentHash != hashContent(scanItems[0].HTML) || snapshotRepository.saved[0].LastScannedAt == nil {
		t.Fatalf("saved scan snapshot = %+v, want fetched snapshot/hash and scan time", snapshotRepository.saved)
	}
	if len(deletedContentIDs) != 1 || deletedContentIDs[0] != 12 {
		t.Fatalf("active issues deleted for content IDs %v, want [12]", deletedContentIDs)
	}
	if len(createdIssues) != 1 || createdIssues[0].Status() != domain.IssueStatusActive || createdIssues[0].ScanRule().String() != "new_rule" {
		t.Fatalf("unexpected created issues: %+v", createdIssues)
	}
	if len(resolvedReferenceInputs) != 1 || resolvedReferenceInputs[0].ContentItemID != 12 || resolvedReferenceInputs[0].Value != "x" {
		t.Fatalf("unexpected provider reference resolution input: %+v", resolvedReferenceInputs)
	}
	if len(fileReferenceRepository.saved) != 1 || fileReferenceRepository.saved[0].FileID != 90 || fileReferenceRepository.saved[0].ContentItemID != 12 {
		t.Fatalf("unexpected accessibility file references: %+v", fileReferenceRepository.saved)
	}
	if fileReferenceRepository.saved[0].XPath != "/html/body/img" {
		t.Fatalf("stored reference XPath = %q, want %q", fileReferenceRepository.saved[0].XPath, "/html/body/img")
	}
	if len(issues) != 2 || issues[0] != fixedIssue || issues[1] != newIssue {
		t.Fatalf("returned issues = %+v, want fixed and new issue", issues)
	}
}

func TestScanContentItemDoesNotPersistSnapshotIfFetchOrScanFails(t *testing.T) {
	for _, test := range []struct {
		name       string
		refreshErr error
		scanErr    error
	}{
		{name: "content fetch failure", refreshErr: errors.New("LMS unavailable")},
		{name: "scanner failure", scanErr: errors.New("scanner unavailable")},
	} {
		t.Run(test.name, func(t *testing.T) {
			deletes := 0
			repo := &infrastructure.MockHTMLIssueRepository{
				DeleteActiveByIDsFunc: func(context.Context, []int64) error { deletes++; return nil },
				CreateManyFunc:        func(context.Context, []*domain.HTMLIssue) ([]*domain.HTMLIssue, error) { return nil, nil },
				GetByContentItemFunc:  func(context.Context, int64) ([]*domain.HTMLIssue, error) { return nil, nil },
			}
			snapshotRepository := &scanContentSnapshotRepository{}
			useCase := NewScanContentItemUseCase(
				repo,
				scanContentItemRefresher{fetch: func(context.Context, auth.Principal, int64, map[string]any) (lms.RefreshedContentItem, error) {
					return lms.RefreshedContentItem{CourseID: 42, HTML: "<p>item</p>", HTMLFetched: true}, test.refreshErr
				}},
				scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
					return nil, nil
				}),
				&scanContentFileReferenceRepository{},
				scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
					return domain.ScanContentResult{}, test.scanErr
				}),
				snapshotRepository,
			)

			_, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: auth.Principal{AgentID: 17, TenantID: 7}, ContentItemID: 12})
			if err == nil {
				t.Fatal("Execute returned nil error")
			}
			if deletes != 0 {
				t.Fatalf("deleted active issues %d times before scan succeeded", deletes)
			}
			if len(snapshotRepository.saved) != 0 {
				t.Fatalf("saved scan snapshot after failure: %+v", snapshotRepository.saved)
			}
		})
	}
}

func TestScanContentItemRejectsScannerResultsForOtherContent(t *testing.T) {
	deletes := 0
	repo := &infrastructure.MockHTMLIssueRepository{
		DeleteActiveByIDsFunc: func(context.Context, []int64) error { deletes++; return nil },
	}
	useCase := NewScanContentItemUseCase(
		repo,
		scanContentItemRefresher{fetch: func(context.Context, auth.Principal, int64, map[string]any) (lms.RefreshedContentItem, error) {
			return lms.RefreshedContentItem{CourseID: 42, HTML: "<p>item</p>", HTMLFetched: true}, nil
		}},
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, int64, []lms.FileReferenceInput) ([]lms.ResolvedFileReference, error) {
			return nil, nil
		}),
		&scanContentFileReferenceRepository{},
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			return domain.ScanContentResult{Issues: []domain.ScanResult{{
				ContentItemID: 99, ScanRule: "other", Severity: domain.IssueSeverityError,
			}}}, nil
		}),
		&scanContentSnapshotRepository{},
	)

	if _, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: auth.Principal{AgentID: 17, TenantID: 7}, ContentItemID: 12}); err == nil {
		t.Fatal("Execute returned nil error for scanner result from another content item")
	}
	if deletes != 0 {
		t.Fatal("deleted existing issues after scanner returned an invalid item ID")
	}
}
