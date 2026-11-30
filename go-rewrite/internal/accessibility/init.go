package accessibility

import (
	"database/sql"
	"net/http"
	"time"

	"rewritetest/internal/accessibility/internal"
	"rewritetest/internal/accessibility/internal/application"
	"rewritetest/internal/accessibility/internal/domain"
	"rewritetest/internal/accessibility/internal/infrastructure"
	"rewritetest/internal/auth"
	"rewritetest/internal/lms"
	"rewritetest/internal/realtime"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type Module struct {
	handler                 *internal.Handler
	authenticator           auth.Authenticator
	uploadSessionRepository domain.FileUploadSessionRepository
}

func New(
	db *sql.DB,
	redisClient *redis.Client,
	realtimePublisher realtime.Publisher,
	courseContentAuthorizer application.CourseContentAuthorizer,
	lmsModule interface {
		application.LMSDataService
		application.LMSContentRefresher
	},
	lmsFileReferences application.LMSFileReferenceService,
	fileDataService application.FileDataService,
	courseRetriever application.CourseRetriever,
	fileUploader lms.FileUploader,
	htmlContentUpdater application.HTMLContentUpdater,
	htmlContentRetriever application.HTMLContentRetriever,
	authenticator auth.Authenticator,
) *Module {
	httpClient := &http.Client{}
	baseURL := "http://udoit3-ace:3000"
	contentScanner := infrastructure.NewEqualAccessScanner(httpClient, baseURL)
	reportRepository := infrastructure.NewMySQLReportRepository(db)
	htmlIssueRepository := infrastructure.NewMySQLIssueRepository(db)
	fileIssueRepository := infrastructure.NewMySQLFileIssueRepository(db)
	fileReferenceRepository := infrastructure.NewMySQLFileReferenceRepository(db)
	fileUploadSessionRepository := infrastructure.NewRedisFileUploadSessionRepository(redisClient, 15*time.Minute, "file_upload_session:")
	scanRepository := infrastructure.NewMySQLCourseScanRepository(db)
	contentScanSnapshotRepository := infrastructure.NewMySQLContentScanSnapshotRepository(db)

	scanCourseUseCase := application.NewScanCourseUseCase(
		htmlIssueRepository,
		fileIssueRepository,
		lmsModule,
		lmsFileReferences,
		fileReferenceRepository,
		contentScanner,
		scanRepository,
		application.NewCreateReportUseCase(reportRepository, htmlIssueRepository, fileIssueRepository),
		contentScanSnapshotRepository,
	)
	scanContentItemUseCase := application.NewScanContentItemUseCase(
		htmlIssueRepository,
		lmsModule,
		lmsFileReferences,
		fileReferenceRepository,
		contentScanner,
		contentScanSnapshotRepository,
	)
	fixHTMLIssueUseCase := application.NewFixHTMLIssueUseCase(htmlIssueRepository, htmlContentUpdater)
	getHTMLIssueContentUseCase := application.NewGetHTMLIssueContentUseCase(htmlIssueRepository, htmlContentRetriever)

	markFileAsReviewedUseCase := application.NewFileissueReviewedUseCase(
		fileIssueRepository,
	)
	beginFileReplacementUseCase := application.NewBeginFileReplacementUseCase(
		fileIssueRepository,
		fileDataService,
		courseRetriever,
		fileUploader,
		fileUploadSessionRepository,
		15*time.Minute,
	)
	completeFileReplacementUseCase := application.NewCompleteFileReplacementUseCase(
		fileIssueRepository,
		fileDataService,
		courseRetriever,
		fileUploader,
		fileUploadSessionRepository,
	)
	revertFileReplacementUseCase := application.NewRevertFileReplacementUseCase(
		fileIssueRepository,
		fileDataService,
		courseRetriever,
	)
	handler := internal.NewHandler(
		scanCourseUseCase,
		application.NewGetReportHistoryUseCase(reportRepository),
		fixHTMLIssueUseCase,
		getHTMLIssueContentUseCase,
		markFileAsReviewedUseCase,
		beginFileReplacementUseCase,
		completeFileReplacementUseCase,
		revertFileReplacementUseCase,
		realtimePublisher,
		courseContentAuthorizer,
		scanContentItemUseCase,
	)

	return &Module{
		handler:                 handler,
		authenticator:           authenticator,
		uploadSessionRepository: fileUploadSessionRepository,
	}
}

func (m *Module) RegisterRoutes(rg *gin.RouterGroup) {
	m.handler.RegisterRoutes(rg, m.authenticator)
}
