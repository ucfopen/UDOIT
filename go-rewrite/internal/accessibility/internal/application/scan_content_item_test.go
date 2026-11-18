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
	fetch  func(context.Context, auth.Principal, int64) (lms.RefreshedContentItem, error)
	update func(context.Context, auth.Principal, int64, string) error
}

func (r scanContentItemRefresher) FetchContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64) (lms.RefreshedContentItem, error) {
	return r.fetch(ctx, principal, contentItemID)
}

func (r scanContentItemRefresher) UpdateContentHash(ctx context.Context, principal auth.Principal, contentItemID int64, html string) error {
	if r.update != nil {
		return r.update(ctx, principal, contentItemID, html)
	}
	return nil
}

func TestScanContentItemScansOnlyRequestedItemAndPreservesResolvedIssues(t *testing.T) {
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	fixedIssue := domain.RehydrateHTMLIssue(5, 12, "fixed_rule", "/html/body/a", domain.IssueStatusFixed, domain.IssueSeverityError, 17, time.Now(), nil, time.Now(), time.Now())
	reviewedIssue := domain.RehydrateHTMLIssue(6, 12, "reviewed_rule", "/html/body/p", domain.IssueStatusMarkedAsReviewed, domain.IssueSeveritySuggestion, 17, time.Now(), nil, time.Now(), time.Now())
	newIssue := domain.NewHTMLIssue(12, "new_rule", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, map[string]any{"reason": "missing alt"})
	var deletedContentIDs []int64
	var createdIssues []*domain.HTMLIssue
	var scanItems []domain.ScanItem
	var referencesRequest lms.AddFileReferencesRequest
	var hashedContent string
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
			return []*domain.HTMLIssue{fixedIssue, reviewedIssue, newIssue}, nil
		},
	}
	useCase := NewScanContentItemUseCase(
		repo,
		scanContentItemRefresher{
			fetch: func(_ context.Context, gotPrincipal auth.Principal, contentItemID int64) (lms.RefreshedContentItem, error) {
				if gotPrincipal != principal || contentItemID != 12 {
					t.Fatalf("unexpected refresh request principal=%+v contentItemID=%d", gotPrincipal, contentItemID)
				}
				return lms.RefreshedContentItem{CourseID: 42, HTML: "<main><img src='x'></main>"}, nil
			},
			update: func(_ context.Context, gotPrincipal auth.Principal, contentItemID int64, html string) error {
				if gotPrincipal != principal || contentItemID != 12 {
					t.Fatalf("unexpected hash update principal=%+v contentItemID=%d", gotPrincipal, contentItemID)
				}
				hashedContent = html
				return nil
			},
		},
		scanCourseReferenceServiceFunc(func(_ context.Context, gotPrincipal auth.Principal, request lms.AddFileReferencesRequest) error {
			if gotPrincipal != principal {
				t.Fatalf("unexpected reference principal: %+v", gotPrincipal)
			}
			referencesRequest = request
			return nil
		}),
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
	)

	issues, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: principal, ContentItemID: 12})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(scanItems) != 1 || scanItems[0].ContentItemID != 12 || scanItems[0].HTML != "<main><img src='x'></main>" {
		t.Fatalf("scanner items = %+v, want exactly refreshed item 12", scanItems)
	}
	if hashedContent != scanItems[0].HTML {
		t.Fatalf("cached content hash updated for %q, want scanned HTML %q", hashedContent, scanItems[0].HTML)
	}
	if len(deletedContentIDs) != 1 || deletedContentIDs[0] != 12 {
		t.Fatalf("active issues deleted for content IDs %v, want [12]", deletedContentIDs)
	}
	if len(createdIssues) != 1 || createdIssues[0].Status() != domain.IssueStatusActive || createdIssues[0].ScanRule().String() != "new_rule" {
		t.Fatalf("unexpected created issues: %+v", createdIssues)
	}
	if referencesRequest.CourseID != 42 || len(referencesRequest.ContentItemIDs) != 1 || referencesRequest.ContentItemIDs[0] != 12 || len(referencesRequest.References) != 1 {
		t.Fatalf("unexpected file-reference refresh request: %+v", referencesRequest)
	}
	if len(issues) != 3 || issues[0] != fixedIssue || issues[1] != reviewedIssue || issues[2] != newIssue {
		t.Fatalf("returned issues = %+v, want fixed, reviewed, and new issue", issues)
	}
}

func TestScanContentItemDoesNotDeleteIssuesIfFetchOrScanFails(t *testing.T) {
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
			hashUpdates := 0
			useCase := NewScanContentItemUseCase(
				repo,
				scanContentItemRefresher{
					fetch: func(context.Context, auth.Principal, int64) (lms.RefreshedContentItem, error) {
						return lms.RefreshedContentItem{CourseID: 42, HTML: "<p>item</p>"}, test.refreshErr
					},
					update: func(context.Context, auth.Principal, int64, string) error { hashUpdates++; return nil },
				},
				scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, lms.AddFileReferencesRequest) error { return nil }),
				scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
					return domain.ScanContentResult{}, test.scanErr
				}),
			)

			_, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: auth.Principal{AgentID: 17, TenantID: 7}, ContentItemID: 12})
			if err == nil {
				t.Fatal("Execute returned nil error")
			}
			if deletes != 0 {
				t.Fatalf("deleted active issues %d times before scan succeeded", deletes)
			}
			if hashUpdates != 0 {
				t.Fatalf("updated cached hash %d times after scan failure", hashUpdates)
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
		scanContentItemRefresher{fetch: func(context.Context, auth.Principal, int64) (lms.RefreshedContentItem, error) {
			return lms.RefreshedContentItem{CourseID: 42, HTML: "<p>item</p>"}, nil
		}},
		scanCourseReferenceServiceFunc(func(context.Context, auth.Principal, lms.AddFileReferencesRequest) error { return nil }),
		scanCourseScannerFunc(func(context.Context, []domain.ScanItem) (domain.ScanContentResult, error) {
			return domain.ScanContentResult{Issues: []domain.ScanResult{{
				ContentItemID: 99, ScanRule: "other", Severity: domain.IssueSeverityError,
			}}}, nil
		}),
	)

	if _, err := useCase.Execute(context.Background(), ScanContentItemCommand{Principal: auth.Principal{AgentID: 17, TenantID: 7}, ContentItemID: 12}); err == nil {
		t.Fatal("Execute returned nil error for scanner result from another content item")
	}
	if deletes != 0 {
		t.Fatal("deleted existing issues after scanner returned an invalid item ID")
	}
}
