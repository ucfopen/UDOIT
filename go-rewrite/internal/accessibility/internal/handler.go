package internal

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"rewritetest/internal/accessibility/internal/application"
	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/auth"
	"rewritetest/internal/lms"
	"rewritetest/internal/realtime"
	"rewritetest/internal/shared/apperr"
	sharedAuth "rewritetest/internal/shared/auth"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	scanCourseUseCase interface {
		Execute(context.Context, sharedAuth.Principal, int64) (application.ScanCourseResult, error)
	}
	getReportHistoryUseCase interface {
		Execute(context.Context, application.GetReportHistoryQuery) ([]*domain.Report, error)
	}
	fixHTMLIssueUseCase            *application.FixHTMLIssueUseCase
	getHTMLIssueContentUseCase     *application.GetHTMLIssueContentUseCase
	markFileAsReviewedUseCase      *application.MarkFileAsReviewedUseCase
	beginFileReplacementUseCase    *application.BeginFileReplacementUseCase
	completeFileReplacementUseCase *application.CompleteFileReplacementUseCase
	revertFileReplacementUseCase   interface {
		Execute(context.Context, application.RevertFileReplacementCommand) (lms.File, error)
	}
	scanCoordinator           *scanCoordinator
	scanCourseProgressUseCase interface {
		ExecuteWithProgress(context.Context, sharedAuth.Principal, int64, func(string)) (application.ScanCourseResult, error)
	}
	scanContentItemUseCase interface {
		Execute(context.Context, application.ScanContentItemCommand) ([]*domain.HTMLIssue, error)
	}
	scanPublisher           realtime.Publisher
	courseContentAuthorizer interface {
		CanReadCourseContent(context.Context, sharedAuth.Principal, int64) (bool, error)
	}
}

func NewHandler(
	scanCourseUseCase interface {
		Execute(context.Context, sharedAuth.Principal, int64) (application.ScanCourseResult, error)
	},
	getReportHistoryUseCase interface {
		Execute(context.Context, application.GetReportHistoryQuery) ([]*domain.Report, error)
	},
	fixHTMLIssueUseCase *application.FixHTMLIssueUseCase,
	getHTMLIssueContentUseCase *application.GetHTMLIssueContentUseCase,
	markFileAsReviewedUseCase *application.MarkFileAsReviewedUseCase,
	beginFileReplacementUseCase *application.BeginFileReplacementUseCase,
	completeFileReplacementUseCase *application.CompleteFileReplacementUseCase,
	revertFileReplacementUseCase interface {
		Execute(context.Context, application.RevertFileReplacementCommand) (lms.File, error)
	},
	scanPublisher realtime.Publisher,
	courseContentAuthorizer interface {
		CanReadCourseContent(context.Context, sharedAuth.Principal, int64) (bool, error)
	},
	scanContentItemUseCase interface {
		Execute(context.Context, application.ScanContentItemCommand) ([]*domain.HTMLIssue, error)
	},
) *Handler {
	handler := &Handler{
		scanCourseUseCase:              scanCourseUseCase,
		getReportHistoryUseCase:        getReportHistoryUseCase,
		fixHTMLIssueUseCase:            fixHTMLIssueUseCase,
		getHTMLIssueContentUseCase:     getHTMLIssueContentUseCase,
		markFileAsReviewedUseCase:      markFileAsReviewedUseCase,
		beginFileReplacementUseCase:    beginFileReplacementUseCase,
		completeFileReplacementUseCase: completeFileReplacementUseCase,
		revertFileReplacementUseCase:   revertFileReplacementUseCase,
		scanCoordinator:                newScanCoordinator(),
		scanPublisher:                  scanPublisher,
		courseContentAuthorizer:        courseContentAuthorizer,
		scanContentItemUseCase:         scanContentItemUseCase,
	}
	if progressUseCase, ok := scanCourseUseCase.(interface {
		ExecuteWithProgress(context.Context, sharedAuth.Principal, int64, func(string)) (application.ScanCourseResult, error)
	}); ok {
		handler.scanCourseProgressUseCase = progressUseCase
	}
	return handler
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, authenticator auth.Authenticator) {
	rg.Use(authenticator.WithAuth())
	rg.POST("/scan/courses/:courseId", h.handleScanCourse)
	rg.POST("/scan/content-items/:contentItemId", h.handleScanContentItem)
	rg.GET("/courses/:courseId/reports", h.handleGetReportHistory)
	rg.POST("/issues/:id/html", h.handleFixHTMLIssue)
	rg.GET("/issues/:id/html", h.handleGetHTMLIssueContent)
	rg.PATCH("/mark-file-reviewed/issues/:id", h.handleMarkFileIssueAsReviewed)
	rg.POST("/file-issues/:id/upload", h.handleBeginFileReplacement)
	rg.POST("/file-issues/:id/upload/complete", h.handleCompleteFileReplacement)
	rg.POST("/file-issues/:id/revert", h.handleRevertFileReplacement)
}

func (h *Handler) handleGetHTMLIssueContent(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	issueID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || issueID <= 0 {
		c.Error(apperr.Validation("Issue ID must be a valid integer"))
		return
	}
	html, err := h.getHTMLIssueContentUseCase.Execute(c.Request.Context(), application.GetHTMLIssueContentCommand{
		Principal: principal,
		IssueID:   issueID,
	})
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, map[string]string{"html": html})
}

type fixHTMLIssueRequest struct {
	HTML *string `json:"html"`
}

func (h *Handler) handleFixHTMLIssue(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	issueID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || issueID <= 0 {
		c.Error(apperr.Validation("Issue ID must be a valid integer"))
		return
	}
	var request fixHTMLIssueRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.HTML == nil {
		c.Error(apperr.Validation("HTML is required"))
		return
	}
	issue, err := h.fixHTMLIssueUseCase.Execute(c.Request.Context(), application.FixHTMLIssueCommand{
		Principal: principal,
		IssueID:   issueID,
		HTML:      *request.HTML,
	})
	if err != nil {
		c.Error(err)
		return
	}
	scanResult := gin.H{"scanFailed": false}
	issues, scanErr := h.scanContentItemUseCase.Execute(c.Request.Context(), application.ScanContentItemCommand{
		Principal:     principal,
		ContentItemID: issue.ContentItemID,
	})
	if scanErr != nil {
		scanResult["scanFailed"] = true
		scanResult["scanError"] = scanErr.Error()
	} else {
		scanResult["issues"] = serializeHTMLIssues(issues)
	}
	response := gin.H{"issue": htmlIssueResponse{
		ID: issue.ID, ContentItemID: issue.ContentItemID, ScanRuleID: issue.ScanRuleID,
		ContentXPath: issue.ContentXPath, Status: issue.Status, Severity: issue.Severity,
		Details: issue.Details, FixedBy: issue.FixedBy, FixedAt: issue.FixedAt,
	}}
	for key, value := range scanResult {
		response[key] = value
	}
	c.JSON(http.StatusOK, response)
}

type beginFileReplacementRequest struct {
	FileName string `json:"fileName" binding:"required"`
	FileSize int64  `json:"fileSize"`
}

type completeFileReplacementRequest struct {
	UploadSessionID string         `json:"uploadSessionId" binding:"required"`
	UploadResponse  map[string]any `json:"uploadResponse" binding:"required"`
}

type fileUploadInstructionResponse struct {
	UploadSessionID string            `json:"uploadSessionId"`
	Method          string            `json:"method"`
	URL             string            `json:"url"`
	Fields          map[string]string `json:"fields"`
	Headers         map[string]string `json:"headers"`
	ExpiresAt       string            `json:"expiresAt,omitempty"`
}

type fileResponse struct {
	ID                int64          `json:"id"`
	CourseID          int64          `json:"courseId"`
	IsReplacement     bool           `json:"isReplacement"`
	Reviewed          bool           `json:"reviewed"`
	ReplacementFileID *int64         `json:"replacementFileId,omitempty"`
	FileName          string         `json:"fileName"`
	FileType          string         `json:"fileType"`
	UpdatedAt         string         `json:"updatedAt"`
	FileSize          int64          `json:"fileSize"`
	DownloadURL       string         `json:"downloadUrl"`
	ExternalID        string         `json:"externalId"`
	ExternalData      map[string]any `json:"externalData"`
}

type htmlIssueResponse struct {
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

type reportResponse struct {
	ID                 int64          `json:"id"`
	CourseID           int64          `json:"courseId"`
	CourseScanID       int64          `json:"courseScanId"`
	ErrorCount         int            `json:"errorCount"`
	SuggestionCount    int            `json:"suggestionCount"`
	FileCount          int            `json:"fileCount"`
	ItemsScanned       int            `json:"itemsScanned"`
	ScanRules          map[string]int `json:"scanRules"`
	FilesTotal         int            `json:"filesTotal"`
	FilesReviewed      int            `json:"filesReviewed"`
	FilesPendingReview int            `json:"filesPendingReview"`
	ScannerVersion     string         `json:"scannerVersion,omitempty"`
	ScannedBy          int64          `json:"scannedBy"`
	ContentFixed       int            `json:"contentFixed"`
	ContentResolved    int            `json:"contentResolved"`
	CreatedAt          string         `json:"createdAt"`
	UpdatedAt          string         `json:"updatedAt"`
}

func serializeReport(report *domain.Report) reportResponse {
	return reportResponse{
		ID: report.ID(), CourseID: report.CourseID(), CourseScanID: report.CourseScanID(),
		ErrorCount: report.ErrorCount(), SuggestionCount: report.SuggestionCount(), FileCount: report.FileCount(),
		ItemsScanned: report.ItemsScanned(), ScanRules: report.ScanRules(), FilesTotal: report.FilesTotal(),
		FilesReviewed: report.FilesReviewed(), FilesPendingReview: report.FilesPendingReview(), ScannerVersion: report.ScannerVersion(),
		ScannedBy: report.ScannedBy(), ContentFixed: report.ContentFixed(), ContentResolved: report.ContentResolved(),
		CreatedAt: report.CreatedAt().Format(time.RFC3339), UpdatedAt: report.UpdatedAt().Format(time.RFC3339),
	}
}

func serializeHTMLIssues(issues []*domain.HTMLIssue) []htmlIssueResponse {
	responses := make([]htmlIssueResponse, 0, len(issues))
	for _, issue := range issues {
		responseIssue := htmlIssueResponse{
			ID: issue.ID(), ContentItemID: issue.ContentItemID(), ScanRuleID: issue.ScanRule().String(),
			ContentXPath: issue.ContentXPath(), Status: issue.Status().String(), Severity: issue.Severity().String(),
			Details: issue.Details(), FixedBy: issue.FixedBy(),
		}
		if !issue.FixedAt().IsZero() {
			responseIssue.FixedAt = issue.FixedAt().Format(time.RFC3339)
		}
		responses = append(responses, responseIssue)
	}
	return responses
}

func (h *Handler) handleBeginFileReplacement(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}

	fileIssueID, err := parseFileIssueID(c)
	if err != nil {
		c.Error(err)
		return
	}

	var request beginFileReplacementRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.FileName) == "" {
		c.Error(apperr.Validation("A file name is required"))
		return
	}

	result, err := h.beginFileReplacementUseCase.Execute(c.Request.Context(), application.BeginFileReplacementCommand{
		Principal:   principal,
		FileIssueID: fileIssueID,
		NewFileName: request.FileName,
		NewFileSize: request.FileSize,
	})
	if err != nil {
		c.Error(err)
		return
	}

	response := fileUploadInstructionResponse{
		UploadSessionID: result.UploadSessionID,
		Method:          result.Instruction.Method,
		URL:             result.Instruction.URL,
		Fields:          result.Instruction.Fields,
		Headers:         result.Instruction.Headers,
	}
	if !result.Instruction.ExpiresAt.IsZero() {
		response.ExpiresAt = result.Instruction.ExpiresAt.Format(time.RFC3339)
	}

	c.JSON(http.StatusOK, response)
}

func (h *Handler) handleCompleteFileReplacement(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}

	fileIssueID, err := parseFileIssueID(c)
	if err != nil {
		c.Error(err)
		return
	}

	var request completeFileReplacementRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.UploadSessionID) == "" || len(request.UploadResponse) == 0 {
		c.Error(apperr.Validation("An upload session ID and upload response are required"))
		return
	}

	file, err := h.completeFileReplacementUseCase.Execute(c.Request.Context(), application.CompleteFileReplacementCommand{
		Principal:       principal,
		FileIssueID:     fileIssueID,
		UploadSessionID: request.UploadSessionID,
		UploadResponse:  request.UploadResponse,
	})
	if err != nil {
		c.Error(err)
		return
	}

	c.JSON(http.StatusOK, map[string]any{"file": fileResponse{
		ID: file.ID, CourseID: file.CourseID, IsReplacement: file.IsReplacement,
		FileName: file.FileName, FileType: file.FileType, UpdatedAt: file.UpdatedAt.Format(time.RFC3339),
		FileSize: file.FileSize, DownloadURL: file.DownloadURL, ExternalID: file.ExternalID,
		ExternalData: file.ExternalData,
	}})
}

func (h *Handler) handleRevertFileReplacement(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	fileIssueID, err := parseFileIssueID(c)
	if err != nil {
		c.Error(err)
		return
	}
	if h.revertFileReplacementUseCase == nil {
		c.Error(apperr.Internal("File replacement reversion is not configured"))
		return
	}
	original, err := h.revertFileReplacementUseCase.Execute(c.Request.Context(), application.RevertFileReplacementCommand{
		Principal:   principal,
		FileIssueID: fileIssueID,
	})
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, map[string]any{"file": fileResponse{
		ID: original.ID, CourseID: original.CourseID, IsReplacement: original.IsReplacement,
		Reviewed: false,
		FileName: original.FileName, FileType: original.FileType, UpdatedAt: original.UpdatedAt.Format(time.RFC3339),
		FileSize: original.FileSize, DownloadURL: original.DownloadURL, ExternalID: original.ExternalID,
		ExternalData: original.ExternalData,
	}, "reviewed": false, "replacementFileId": nil})
}

func parseFileIssueID(c *gin.Context) (int64, error) {
	issueIDParam := c.Param("id")
	if issueIDParam == "" {
		return 0, apperr.Validation("File issue ID is required")
	}

	issueID, err := strconv.ParseInt(issueIDParam, 10, 64)
	if err != nil || issueID <= 0 {
		return 0, apperr.Validation("File issue ID must be a valid integer")
	}
	return issueID, nil
}

func (h *Handler) authorizeReportCourse(c *gin.Context) (sharedAuth.Principal, int64, bool) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return sharedAuth.Principal{}, 0, false
	}
	courseID, err := strconv.ParseInt(c.Param("courseId"), 10, 64)
	if err != nil || courseID <= 0 {
		c.Error(apperr.Validation("Course ID must be a valid positive integer"))
		return sharedAuth.Principal{}, 0, false
	}
	if principal.CourseID > 0 && principal.CourseID != courseID {
		c.Error(apperr.New(apperr.CodeNotFound, "Course not found"))
		return sharedAuth.Principal{}, 0, false
	}
	canRead, err := h.courseContentAuthorizer.CanReadCourseContent(c.Request.Context(), principal, courseID)
	if err != nil {
		c.Error(err)
		return sharedAuth.Principal{}, 0, false
	}
	if !canRead {
		c.Error(apperr.Forbidden("User cannot read course content"))
		return sharedAuth.Principal{}, 0, false
	}
	return principal, courseID, true
}

func (h *Handler) handleGetReportHistory(c *gin.Context) {
	_, courseID, ok := h.authorizeReportCourse(c)
	if !ok {
		return
	}
	reports, err := h.getReportHistoryUseCase.Execute(c.Request.Context(), application.GetReportHistoryQuery{CourseID: courseID})
	if err != nil {
		c.Error(err)
		return
	}
	responses := make([]reportResponse, 0, len(reports))
	for _, report := range reports {
		responses = append(responses, serializeReport(report))
	}
	c.JSON(http.StatusOK, gin.H{"reports": responses})
}

func (h *Handler) handleScanCourse(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}

	courseIDParam := c.Param("courseId")
	if courseIDParam == "" {
		c.Error(apperr.Validation("Course ID is required"))
		return
	}
	courseID, err := strconv.ParseInt(courseIDParam, 10, 64)
	if err != nil {
		c.Error(apperr.Validation("Course ID must be a valid integer"))
		return
	}

	canRead, err := h.courseContentAuthorizer.CanReadCourseContent(c.Request.Context(), principal, courseID)
	if err != nil {
		c.Error(err)
		return
	}
	if !canRead {
		c.Error(apperr.Forbidden("User cannot read course content"))
		return
	}

	scanResult, err := h.scanCoordinator.Do(c.Request.Context(), principal.TenantID, principal.AgentID, courseID, func(scanCtx context.Context, progress func(string)) (application.ScanCourseResult, error) {
		var result application.ScanCourseResult
		var scanErr error
		if h.scanCourseProgressUseCase != nil {
			result, scanErr = h.scanCourseProgressUseCase.ExecuteWithProgress(scanCtx, principal, courseID, progress)
		} else {
			result, scanErr = h.scanCourseUseCase.Execute(scanCtx, principal, courseID)
		}
		if scanErr != nil {
			return application.ScanCourseResult{}, scanErr
		}
		return result, nil
	}, func(stage string) {
		payload, marshalErr := json.Marshal(map[string]any{"courseId": courseID, "stage": stage})
		if marshalErr == nil && h.scanPublisher != nil {
			_ = h.scanPublisher.Publish(context.Background(), principal.TenantID, principal.AgentID, realtime.Event{Name: "scan.progress", Data: payload})
		}
	})
	if err != nil {
		c.Error(err)
		return
	}

	hierarchyNodes := scanResult.HierarchyNodes
	if hierarchyNodes == nil {
		hierarchyNodes = []application.ScanHierarchyNode{}
	}
	resourceMemberships := scanResult.ResourceMemberships
	if resourceMemberships == nil {
		resourceMemberships = []application.ScanResourceMembership{}
	}
	c.JSON(http.StatusOK, map[string]any{
		"issues": serializeHTMLIssues(scanResult.Issues), "files": scanResult.Files,
		"hierarchyNodes": hierarchyNodes, "resourceMemberships": resourceMemberships,
	})
}

func (h *Handler) handleScanContentItem(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	contentItemID, err := strconv.ParseInt(c.Param("contentItemId"), 10, 64)
	if err != nil || contentItemID <= 0 {
		c.Error(apperr.Validation("Content item ID must be a valid positive integer"))
		return
	}
	if h.scanContentItemUseCase == nil {
		c.Error(apperr.Internal("Content item scanning is not configured"))
		return
	}
	issues, err := h.scanContentItemUseCase.Execute(c.Request.Context(), application.ScanContentItemCommand{
		Principal:     principal,
		ContentItemID: contentItemID,
	})
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, map[string]any{"contentItemId": contentItemID, "issues": serializeHTMLIssues(issues)})
}

func (h *Handler) handleMarkFileIssueAsReviewed(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	fileIssueIDParam := c.Param("id")
	if fileIssueIDParam == "" {
		c.Error(apperr.Validation("file issue ID is required"))
		return
	}

	fileIssueID, err := strconv.ParseInt(fileIssueIDParam, 10, 64)
	if err != nil {
		c.Error(apperr.Validation("File issue id must be a valid number"))
		return
	}

	err = h.markFileAsReviewedUseCase.Execute(c.Request.Context(), application.MarkFileReviewedCommand{
		UserID:      principal.AgentID,
		FileIssueID: fileIssueID,
	})
	if err != nil {
		c.Error(err)
		return
	}

	c.Status(200) // OK
}
