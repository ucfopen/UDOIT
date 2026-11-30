package internal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rewritetest/internal/accessibility/internal/application"
	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/accessibility/internal/infrastructure"
	"rewritetest/internal/lms"
	"rewritetest/internal/shared/auth"
	sharedAuth "rewritetest/internal/shared/auth"
	"rewritetest/internal/shared/http/middleware"

	"github.com/gin-gonic/gin"
)

type principalAuthenticator struct{ principal auth.Principal }

func (a principalAuthenticator) WithAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sharedAuth.SetPrincipal(c, a.principal)
		c.Next()
	}
}

type htmlUpdaterFunc func(context.Context, auth.Principal, int64, string) error

func (f htmlUpdaterFunc) UpdateContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64, html string) error {
	return f(ctx, principal, contentItemID, html)
}

type htmlRetrieverFunc func(context.Context, auth.Principal, int64) (string, error)

func (f htmlRetrieverFunc) GetContentHTML(ctx context.Context, principal auth.Principal, contentItemID int64) (string, error) {
	return f(ctx, principal, contentItemID)
}

type scanCourseUseCaseFunc func(context.Context, auth.Principal, int64) (application.ScanCourseResult, error)

func (f scanCourseUseCaseFunc) Execute(ctx context.Context, principal auth.Principal, courseID int64) (application.ScanCourseResult, error) {
	return f(ctx, principal, courseID)
}

type reportHistoryUseCaseFunc func(context.Context, application.GetReportHistoryQuery) ([]*domain.Report, error)

func (f reportHistoryUseCaseFunc) Execute(ctx context.Context, query application.GetReportHistoryQuery) ([]*domain.Report, error) {
	return f(ctx, query)
}

type scanContentItemUseCaseFunc func(context.Context, application.ScanContentItemCommand) ([]*domain.HTMLIssue, error)

func (f scanContentItemUseCaseFunc) Execute(ctx context.Context, command application.ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
	return f(ctx, command)
}

type revertFileReplacementUseCaseFunc func(context.Context, application.RevertFileReplacementCommand) (lms.File, error)

func (f revertFileReplacementUseCaseFunc) Execute(ctx context.Context, command application.RevertFileReplacementCommand) (lms.File, error) {
	return f(ctx, command)
}

type testHTMLIssueResponse struct {
	ID            int64          `json:"id,omitempty"`
	ContentItemID int64          `json:"contentItemId,omitempty"`
	ScanRuleID    string         `json:"scanRuleId"`
	ContentXPath  string         `json:"contentXPath"`
	Status        string         `json:"status"`
	Severity      string         `json:"severity"`
	Details       map[string]any `json:"details"`
	FixedBy       int64          `json:"fixedBy,omitempty"`
	FixedAt       string         `json:"fixedAt,omitempty"`
}

type testReportResponse struct {
	ID           int64          `json:"id"`
	CourseID     int64          `json:"courseId"`
	ItemsScanned int            `json:"itemsScanned"`
	ScanRules    map[string]int `json:"scanRules"`
}

type scanCourseProgressUseCaseFunc func(context.Context, auth.Principal, int64, func(string)) (application.ScanCourseResult, error)

func (f scanCourseProgressUseCaseFunc) ExecuteWithProgress(ctx context.Context, principal auth.Principal, courseID int64, progress func(string)) (application.ScanCourseResult, error) {
	return f(ctx, principal, courseID, progress)
}

type courseContentAuthorizerFunc func(context.Context, auth.Principal, int64) (bool, error)

func (f courseContentAuthorizerFunc) CanReadCourseContent(ctx context.Context, principal auth.Principal, courseID int64) (bool, error) {
	return f(ctx, principal, courseID)
}

func testCourseContentAuthorizer() courseContentAuthorizerFunc {
	return func(context.Context, auth.Principal, int64) (bool, error) { return true, nil }
}

func TestFixHTMLIssueRouteSendsHTMLAndMarksIssueFixed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	var gotHTML string
	var updatedIssue *domain.HTMLIssue
	rescannedIssue := domain.RehydrateHTMLIssue(6, 12, "another_rule", "/html/body/p", domain.IssueStatusActive, domain.IssueSeveritySuggestion, 0, time.Time{}, nil, time.Now(), time.Now())
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return issue, nil },
		UpdateFunc:  func(_ context.Context, issue *domain.HTMLIssue) error { updatedIssue = issue; return nil },
	}
	fixUseCase := application.NewFixHTMLIssueUseCase(repo, htmlUpdaterFunc(func(_ context.Context, _ auth.Principal, _ int64, html string) error {
		gotHTML = html
		return nil
	}))
	scanUseCase := scanContentItemUseCaseFunc(func(_ context.Context, command application.ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
		if command.Principal != principal || command.ContentItemID != issue.ContentItemID() {
			t.Fatalf("unexpected targeted scan command: %+v", command)
		}
		return []*domain.HTMLIssue{rescannedIssue}, nil
	})
	handler := NewHandler(nil, nil, fixUseCase, nil, nil, nil, nil, nil, nil, nil, scanUseCase)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	const pageHTML = `<main><h1>Updated page</h1></main>`
	request := httptest.NewRequest(http.MethodPost, "/accessibility/issues/5/html", strings.NewReader(`{"html":"<main><h1>Updated page</h1></main>"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected route status %d: %s", response.Code, response.Body.String())
	}
	if gotHTML != pageHTML {
		t.Fatalf("route sent HTML %q, want %q", gotHTML, pageHTML)
	}
	if updatedIssue != issue || updatedIssue.Status() != domain.IssueStatusFixed || updatedIssue.FixedBy() != principal.AgentID || updatedIssue.FixedAt().IsZero() {
		t.Fatalf("route did not record fixed issue: %+v", updatedIssue)
	}
	var body struct {
		Issue      application.FixHTMLIssueResult `json:"issue"`
		Issues     []testHTMLIssueResponse        `json:"issues"`
		ScanFailed bool                           `json:"scanFailed"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode fix response: %v", err)
	}
	if body.Issue.Status != domain.IssueStatusFixed.String() || body.ScanFailed || len(body.Issues) != 1 || body.Issues[0].ID != rescannedIssue.ID() {
		t.Fatalf("unexpected successful fix response: %+v", body)
	}
	if body.Issues[0].ScanRuleID != "another_rule" || body.Issues[0].Status != domain.IssueStatusActive.String() {
		t.Fatalf("rescanned issue response was empty or incorrect: %+v", body.Issues[0])
	}
}

func TestFixHTMLIssueRouteReturnsPartialSuccessWhenRescanFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.HTMLIssue, error) { return issue, nil },
		UpdateFunc:  func(context.Context, *domain.HTMLIssue) error { return nil },
	}
	fixUseCase := application.NewFixHTMLIssueUseCase(
		repo,
		htmlUpdaterFunc(func(context.Context, auth.Principal, int64, string) error { return nil }),
	)
	scanUseCase := scanContentItemUseCaseFunc(func(context.Context, application.ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
		return nil, errors.New("scanner unavailable")
	})
	handler := NewHandler(nil, nil, fixUseCase, nil, nil, nil, nil, nil, nil, nil, scanUseCase)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: auth.Principal{AgentID: 17, TenantID: 7}})

	request := httptest.NewRequest(http.MethodPost, "/accessibility/issues/5/html", strings.NewReader(`{"html":"<p>fixed</p>"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected partial-success status %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Issue      application.FixHTMLIssueResult `json:"issue"`
		ScanFailed bool                           `json:"scanFailed"`
		ScanError  string                         `json:"scanError"`
		Issues     []testHTMLIssueResponse        `json:"issues"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode partial fix response: %v", err)
	}
	if body.Issue.Status != domain.IssueStatusFixed.String() || !body.ScanFailed || body.ScanError != "scanner unavailable" || body.Issues != nil {
		t.Fatalf("unexpected partial fix response: %+v", body)
	}
}

func TestScanCourseRouteReturnsAllIssuesAsJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fixedAt := time.Date(2026, time.November, 9, 12, 0, 0, 0, time.UTC)
	issues := []*domain.HTMLIssue{
		domain.RehydrateHTMLIssue(3, 10, "old_rule", "/html/body/p", domain.IssueStatusActive, domain.IssueSeveritySuggestion, 0, time.Time{}, map[string]any{"message": "existing"}, fixedAt, fixedAt),
		domain.RehydrateHTMLIssue(4, 11, "new_rule", "/html/body/img", domain.IssueStatusFixed, domain.IssueSeverityError, 17, fixedAt, map[string]any{"message": "new"}, fixedAt, fixedAt),
	}
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	replacementID := int64(55)
	scanUseCase := scanCourseUseCaseFunc(func(_ context.Context, gotPrincipal auth.Principal, courseID int64) (application.ScanCourseResult, error) {
		if gotPrincipal != principal || courseID != 42 {
			t.Fatalf("unexpected scan request: principal=%+v courseID=%d", gotPrincipal, courseID)
		}
		return application.ScanCourseResult{
			Issues: issues,
			Files: []application.ScanFileResult{{
				ID: 34, FileName: "original.pdf", Reviewed: true, ReplacementFileID: &replacementID,
				References: []application.ScanFileReferenceResult{{ContentItemID: 11, XPath: "/html/body/a[1]"}, {ContentItemID: 11, XPath: "/html/body/a[2]"}},
			}},
			HierarchyNodes: []application.ScanHierarchyNode{{ExternalID: "module:9", Kind: "module", Title: "Week 1", Position: 2}},
			ResourceMemberships: []application.ScanResourceMembership{{
				ExternalID: "module-item:92", HierarchyExternalID: "module:9", ResourceKind: "file",
				ResourceExternalID: "file:34", ResourceID: 34, Position: 1,
			}},
		}, nil
	})
	handler := NewHandler(scanUseCase, nil, nil, nil, nil, nil, nil, nil, nil, testCourseContentAuthorizer(), nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	request := httptest.NewRequest(http.MethodPost, "/accessibility/scan/courses/42", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Issues []map[string]any `json:"issues"`
		Files  []struct {
			ID                int64                                 `json:"id"`
			Reviewed          bool                                  `json:"reviewed"`
			ReplacementFileID int64                                 `json:"replacementFileId"`
			References        []application.ScanFileReferenceResult `json:"references"`
		} `json:"files"`
		HierarchyNodes []application.ScanHierarchyNode      `json:"hierarchyNodes"`
		Memberships    []application.ScanResourceMembership `json:"resourceMemberships"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Issues) != 2 {
		t.Fatalf("expected both existing and new issues, got %+v", body.Issues)
	}
	if body.Issues[0]["id"] != float64(3) || body.Issues[0]["scanRuleId"] != "old_rule" || body.Issues[0]["details"].(map[string]any)["message"] != "existing" {
		t.Errorf("unexpected existing issue response: %+v", body.Issues[0])
	}
	if body.Issues[1]["id"] != float64(4) || body.Issues[1]["fixedBy"] != float64(principal.AgentID) || body.Issues[1]["fixedAt"] != fixedAt.Format(time.RFC3339) {
		t.Errorf("unexpected fixed issue response: %+v", body.Issues[1])
	}
	if len(body.Files) != 1 || body.Files[0].ID != 34 || !body.Files[0].Reviewed || body.Files[0].ReplacementFileID != 55 || len(body.Files[0].References) != 2 {
		t.Fatalf("file scan result omitted status or multiple references: %+v", body.Files)
	}
	if len(body.HierarchyNodes) != 1 || body.HierarchyNodes[0].ExternalID != "module:9" {
		t.Fatalf("hierarchy nodes missing from scan response: %+v", body.HierarchyNodes)
	}
	if len(body.Memberships) != 1 || body.Memberships[0].ResourceID != 34 || body.Memberships[0].ResourceExternalID != "file:34" {
		t.Fatalf("resource memberships missing local resource ID: %+v", body.Memberships)
	}
}

func TestScanCourseRouteChecksLMSReadPermissionBeforeJoiningScan(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	canRead := false
	scanRuns := 0
	authorizer := courseContentAuthorizerFunc(func(_ context.Context, gotPrincipal auth.Principal, courseID int64) (bool, error) {
		if gotPrincipal != principal || courseID != 42 {
			t.Fatalf("unexpected permission check: principal=%+v courseID=%d", gotPrincipal, courseID)
		}
		return canRead, nil
	})
	scanUseCase := scanCourseUseCaseFunc(func(context.Context, auth.Principal, int64) (application.ScanCourseResult, error) {
		scanRuns++
		return application.ScanCourseResult{}, nil
	})
	handler := NewHandler(scanUseCase, nil, nil, nil, nil, nil, nil, nil, nil, authorizer, nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/accessibility/scan/courses/42", nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d: %s", response.Code, response.Body.String())
	}
	if scanRuns != 0 {
		t.Fatal("scan started despite user lacking LMS read permission")
	}
	canRead = true
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/accessibility/scan/courses/42", nil))
	if response.Code != http.StatusOK || scanRuns != 1 {
		t.Fatalf("authorized request did not start a scan: status=%d runs=%d body=%s", response.Code, scanRuns, response.Body.String())
	}
}

func TestScanContentItemRouteReturnsRefreshedIssues(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := auth.Principal{AgentID: 17, TenantID: 7, CourseID: 42}
	issues := []*domain.HTMLIssue{
		domain.RehydrateHTMLIssue(5, 12, "old_rule", "/html/body/a", domain.IssueStatusFixed, domain.IssueSeverityError, 17, time.Now(), nil, time.Now(), time.Now()),
		domain.RehydrateHTMLIssue(6, 12, "new_rule", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, map[string]any{"reason": "missing alt"}, time.Now(), time.Now()),
	}
	useCase := scanContentItemUseCaseFunc(func(_ context.Context, command application.ScanContentItemCommand) ([]*domain.HTMLIssue, error) {
		if command.Principal != principal || command.ContentItemID != 12 {
			t.Fatalf("unexpected targeted scan command: %+v", command)
		}
		return issues, nil
	})
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, useCase)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/accessibility/scan/content-items/12", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		ContentItemID int64                   `json:"contentItemId"`
		Issues        []testHTMLIssueResponse `json:"issues"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ContentItemID != 12 || len(body.Issues) != 2 || body.Issues[0].Status != domain.IssueStatusFixed.String() || body.Issues[1].Status != domain.IssueStatusActive.String() {
		t.Fatalf("unexpected targeted scan response: %+v", body)
	}
}

func TestScanContentItemRouteValidatesIDAndConfiguration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: auth.Principal{AgentID: 17, TenantID: 7}})

	invalidIDResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidIDResponse, httptest.NewRequest(http.MethodPost, "/accessibility/scan/content-items/nope", nil))
	if invalidIDResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid ID status = %d, want 400", invalidIDResponse.Code)
	}
	unconfiguredResponse := httptest.NewRecorder()
	router.ServeHTTP(unconfiguredResponse, httptest.NewRequest(http.MethodPost, "/accessibility/scan/content-items/12", nil))
	if unconfiguredResponse.Code != http.StatusInternalServerError {
		t.Fatalf("unconfigured scan status = %d, want 500", unconfiguredResponse.Code)
	}
}

func TestRevertFileReplacementRouteReturnsUpdatedOriginalFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := auth.Principal{AgentID: 17, TenantID: 7, CourseID: 42}
	var gotCommand application.RevertFileReplacementCommand
	useCase := revertFileReplacementUseCaseFunc(func(_ context.Context, command application.RevertFileReplacementCommand) (lms.File, error) {
		gotCommand = command
		return lms.File{ID: 34, CourseID: 42, FileName: "original.pdf", ExternalID: "file:34", UpdatedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}, nil
	})
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, useCase, nil, testCourseContentAuthorizer(), nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/accessibility/file-issues/9/revert", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected revert status %d: %s", response.Code, response.Body.String())
	}
	if gotCommand.Principal != principal || gotCommand.FileIssueID != 9 {
		t.Fatalf("unexpected revert command: %+v", gotCommand)
	}
	var body struct {
		File fileResponse `json:"file"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode revert response: %v", err)
	}
	if body.File.ID != 34 || body.File.FileName != "original.pdf" || body.File.Reviewed || body.File.ReplacementFileID != nil {
		t.Fatalf("unexpected revert response: %+v", body)
	}
}

func TestRevertFileReplacementRouteValidatesFileIssueID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: auth.Principal{AgentID: 17, TenantID: 7}})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/accessibility/file-issues/nope/revert", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid file issue ID status = %d, want 400: %s", response.Code, response.Body.String())
	}
}

func TestReportHistoryRouteReturnsSummariesAndSingleReportRouteIsAbsent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := auth.Principal{AgentID: 17, TenantID: 7, CourseID: 42}
	created := time.Now()
	report := domain.RehydrateReportSummary(7, 42, 123, 2, 1, 1, 5, map[string]int{"image_alt": 2}, 4, 1, 3, "scanner-v1", 17, 0, 0, created, created)
	useCase := reportHistoryUseCaseFunc(func(_ context.Context, query application.GetReportHistoryQuery) ([]*domain.Report, error) {
		if query.CourseID != 42 {
			t.Fatalf("history course ID = %d, want 42", query.CourseID)
		}
		return []*domain.Report{report}, nil
	})
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	authorizer := courseContentAuthorizerFunc(func(context.Context, auth.Principal, int64) (bool, error) { return true, nil })
	handler := NewHandler(nil, useCase, nil, nil, nil, nil, nil, nil, nil, authorizer, nil)
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})
	historyResponse := httptest.NewRecorder()
	router.ServeHTTP(historyResponse, httptest.NewRequest(http.MethodGet, "/accessibility/courses/42/reports", nil))
	var historyBody struct {
		Reports []testReportResponse `json:"reports"`
	}
	if err := json.Unmarshal(historyResponse.Body.Bytes(), &historyBody); err != nil {
		t.Fatalf("decode report history: %v", err)
	}
	if historyResponse.Code != http.StatusOK || len(historyBody.Reports) != 1 || historyBody.Reports[0].ID != 7 || historyBody.Reports[0].CourseID != 42 || historyBody.Reports[0].ItemsScanned != 5 || historyBody.Reports[0].ScanRules["image_alt"] != 2 {
		t.Fatalf("report history route failed: status=%d body=%s", historyResponse.Code, historyResponse.Body.String())
	}
	for _, path := range []string{"/accessibility/courses/42/reports/latest", "/accessibility/courses/42/reports/7"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNotFound && response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("removed route %s returned status %d: %s", path, response.Code, response.Body.String())
		}
	}
}

func TestGetHTMLIssueContentRouteReturnsCurrentHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	issue := domain.RehydrateHTMLIssue(5, 12, "image_alt", "/html/body/img", domain.IssueStatusActive, domain.IssueSeverityError, 0, time.Time{}, nil, time.Now(), time.Now())
	principal := auth.Principal{AgentID: 17, TenantID: 7}
	repo := &infrastructure.MockHTMLIssueRepository{
		GetByIDFunc: func(_ context.Context, id int64) (*domain.HTMLIssue, error) {
			if id != issue.ID() {
				t.Fatalf("unexpected issue ID: %d", id)
			}
			return issue, nil
		},
	}
	getUseCase := application.NewGetHTMLIssueContentUseCase(repo, htmlRetrieverFunc(func(_ context.Context, gotPrincipal auth.Principal, contentItemID int64) (string, error) {
		if gotPrincipal != principal || contentItemID != issue.ContentItemID() {
			t.Fatalf("unexpected LMS retrieval: principal=%+v contentItemID=%d", gotPrincipal, contentItemID)
		}
		return `<main><img src="image.png"></main>`, nil
	}))
	handler := NewHandler(nil, nil, nil, getUseCase, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	handler.RegisterRoutes(router.Group("/accessibility"), principalAuthenticator{principal: principal})

	request := httptest.NewRequest(http.MethodGet, "/accessibility/issues/5/html", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.HTML != `<main><img src="image.png"></main>` {
		t.Fatalf("unexpected HTML response %q", body.HTML)
	}
}
