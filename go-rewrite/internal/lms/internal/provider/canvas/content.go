package canvas

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/shared/apperr"
)

type canvasContentType string

const (
	canvasContentTypePage            canvasContentType = "page"
	canvasContentTypeAssignment      canvasContentType = "assignment"
	canvasContentTypeAnnouncement    canvasContentType = "announcement"
	canvasContentTypeDiscussionTopic canvasContentType = "discussion_topic"
	canvasContentTypeFile            canvasContentType = "file"
	canvasContentTypeQuiz            canvasContentType = "quiz"
	canvasContentTypeQuizQuestion    canvasContentType = "quiz_question"
	canvasContentTypeSyllabus        canvasContentType = "syllabus"
)

func ParseCanvasContentType(s string) (canvasContentType, error) {
	switch s {
	case string(canvasContentTypePage):
		return canvasContentTypePage, nil
	case string(canvasContentTypeAssignment):
		return canvasContentTypeAssignment, nil
	case string(canvasContentTypeAnnouncement):
		return canvasContentTypeAnnouncement, nil
	case string(canvasContentTypeDiscussionTopic):
		return canvasContentTypeDiscussionTopic, nil
	case string(canvasContentTypeFile):
		return canvasContentTypeFile, nil
	case string(canvasContentTypeQuiz):
		return canvasContentTypeQuiz, nil
	case string(canvasContentTypeQuizQuestion):
		return canvasContentTypeQuizQuestion, nil
	case string(canvasContentTypeSyllabus):
		return canvasContentTypeSyllabus, nil
	default:
		return "", apperr.Internal("Invalid content type")
	}
}

func (p canvasContentType) String() string {
	return string(p)
}

func (p *Canvas) GetContent(
	ctx context.Context,
	userID int64,
	course provider.Course,
	currentContent []provider.ContentItem,
) (provider.ContentSnapshot, error) {
	currentByExternalID := make(map[string]provider.ContentItem, len(currentContent))
	for _, item := range currentContent {
		currentByExternalID[item.ExternalID] = item
	}
	canvasCourse, err := p.asCanvasCourse(course)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	pages, err := p.getPages(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}
	assignments, err := p.getAssignments(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	discussionTopics, err := p.getDiscussionTopics(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}
	announcements, err := p.getAnnouncements(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}
	quizzes, err := p.getQuizzes(ctx, userID, canvasCourse.courseID, currentByExternalID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	files, err := p.getFiles(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	modules, err := p.getModules(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	syllabus, err := p.getSyllabus(ctx, userID, canvasCourse.courseID)
	if err != nil {
		return provider.ContentSnapshot{}, err
	}

	quizQuestionsCount := 0
	for _, quiz := range quizzes {
		quizQuestionsCount += len(quiz.Questions)
	}

	totalContent := len(pages) + len(assignments) + len(discussionTopics) + len(announcements) + len(quizzes) + quizQuestionsCount
	for _, file := range files {
		if file.MimeClass == "html" {
			totalContent++
		}
	}
	if syllabus != nil {
		totalContent++
	}

	courseContents := make([]provider.Content, 0, totalContent)
	for _, page := range pages {
		updatedAt := page.UpdatedAt
		courseContents = append(courseContents, provider.Content{
			ExternalID: "page:" + page.URL, // TODO: evaluate whether this is the best external ID
			ExternalData: map[string]any{
				"content_id":   page.PageID,
				"updated_at":   page.UpdatedAt,
				"content_type": string(canvasContentTypePage),
			},
			HTML:        page.Body,
			HTMLFetched: true,
			Snapshot:    canvasContentSnapshot(map[string]any{"updated_at": updatedAt}),
		})
	}

	for _, assignment := range assignments {
		assignmentIDStr := strconv.FormatInt(assignment.ID, 10)
		assignmentHTML := assignment.Description
		courseContents = append(courseContents, provider.Content{
			ExternalID: "assignment:" + assignmentIDStr,
			ExternalData: map[string]any{
				"content_id":   assignment.ID,
				"updated_at":   assignment.UpdatedAt,
				"content_type": string(canvasContentTypeAssignment),
			},
			HTML:        assignmentHTML,
			HTMLFetched: true,
			Snapshot:    canvasContentSnapshot(map[string]any{"updated_at": assignment.UpdatedAt}),
		})
	}

	for _, discussionTopic := range discussionTopics {
		discussionTopicIDStr := strconv.FormatInt(discussionTopic.ID, 10)
		discussionHTML := discussionTopic.Message
		courseContents = append(courseContents, provider.Content{
			ExternalID: "discussion_topic:" + discussionTopicIDStr,
			ExternalData: map[string]any{
				"content_id":   discussionTopic.ID,
				"updated_at":   discussionTopic.UpdatedAt,
				"content_type": string(canvasContentTypeDiscussionTopic),
			},
			HTML:        discussionHTML,
			HTMLFetched: true,
			Snapshot:    canvasContentSnapshot(map[string]any{"updated_at": discussionTopic.UpdatedAt}),
		})
	}

	for _, announcement := range announcements {
		announcementIDStr := strconv.FormatInt(announcement.ID, 10)
		announcementHTML := announcement.Message
		courseContents = append(courseContents, provider.Content{
			ExternalID: "announcement:" + announcementIDStr,
			ExternalData: map[string]any{
				"content_id":   announcement.ID,
				"updated_at":   announcement.UpdatedAt,
				"content_type": string(canvasContentTypeAnnouncement),
			},
			HTML:        announcementHTML,
			HTMLFetched: true,
			Snapshot:    canvasContentSnapshot(map[string]any{"updated_at": announcement.UpdatedAt}),
		})
	}

	for _, quiz := range quizzes {
		quizIDStr := strconv.FormatInt(quiz.ID, 10)
		quizHTML := quiz.Description
		quizSnapshot := map[string]any{
			"version_number": quiz.VersionNumber,
			"published":      quiz.Published,
		}
		if quiz.Published && quiz.QuestionsFetched {
			quizSnapshot["question_snapshot_version"] = quiz.VersionNumber
		}
		courseContents = append(courseContents, provider.Content{
			ExternalID: "quiz:" + quizIDStr,
			ExternalData: map[string]any{
				"content_id":   quiz.ID,
				"updated_at":   quiz.UpdatedAt,
				"content_type": string(canvasContentTypeQuiz),
			},
			HTML:        quizHTML,
			HTMLFetched: true,
			Snapshot:    quizSnapshot,
		})

		for _, question := range quiz.Questions {
			// Include quiz ID because Canvas question IDs may only be unique within a quiz.
			questionIDStr := strconv.FormatInt(question.ID, 10)
			quizIDStr := strconv.FormatInt(quiz.ID, 10)
			questionHTML := question.QuestionText
			questionHTMLFetched := quiz.QuestionsFetched
			questionExternalID := "quiz_question:" + quizIDStr + ":" + questionIDStr
			questionUpdatedAt := question.UpdatedAt
			if !quiz.QuestionsFetched {
				questionHTML = ""
				questionUpdatedAt = ""
			}
			courseContents = append(courseContents, provider.Content{
				ExternalID: questionExternalID,
				ExternalData: map[string]any{
					"content_id":   question.ID,
					"updated_at":   questionUpdatedAt,
					"content_type": string(canvasContentTypeQuizQuestion),
					"quiz_id":      quiz.ID,
				},
				HTML:        questionHTML,
				HTMLFetched: questionHTMLFetched,
				Snapshot: map[string]any{
					"quiz_version_number": quiz.VersionNumber,
					"published":           quiz.Published,
				},
			})
		}
	}

	fileSyncItems := make([]provider.File, len(files))
	fileExternalIDsByCanvasID := make(map[int64]string, len(files))
	for i, file := range files {
		fileIDStr := strconv.FormatInt(file.ID, 10)
		fileExternalIDsByCanvasID[file.ID] = "file:" + fileIDStr
		fileExternalData := map[string]any{
			"file_id": file.ID,
		}

		fileSyncItems[i] = provider.File{
			FileName:     file.DisplayName,
			FileType:     file.MimeClass,
			UpdatedAt:    parseCanvasUpdatedAt(file.UpdatedAt),
			FileSize:     file.Size,
			DownloadURL:  file.URL,
			ExternalID:   "file:" + fileIDStr,
			ExternalData: fileExternalData,
		}

		if file.MimeClass != "html" {
			continue
		}
		if current, ok := currentByExternalID["file:"+fileIDStr]; ok && canReuseCanvasSnapshot(current.Snapshot, normalizeCanvasUpdatedAt(file.UpdatedAt, "")) {
			courseContents = append(courseContents, provider.Content{
				ExternalID:   "file:" + fileIDStr,
				ExternalData: map[string]any{"content_id": file.ID, "updated_at": normalizeCanvasUpdatedAt(file.UpdatedAt, ""), "content_type": string(canvasContentTypeFile), "mime_class": file.MimeClass},
				HTMLFetched:  false,
				Snapshot:     canvasContentSnapshot(map[string]any{"updated_at": normalizeCanvasUpdatedAt(file.UpdatedAt, "")}),
			})
			continue
		}

		html, err := p.getFileHTML(ctx, userID, file.URL)
		if err != nil {
			return provider.ContentSnapshot{}, err
		}

		courseContents = append(courseContents, provider.Content{
			ExternalID: "file:" + fileIDStr,
			ExternalData: map[string]any{
				"content_id":   file.ID,
				"updated_at":   normalizeCanvasUpdatedAt(file.UpdatedAt, ""),
				"content_type": string(canvasContentTypeFile),
				"mime_class":   file.MimeClass,
			},
			HTML:        html,
			HTMLFetched: true,
			Snapshot:    canvasContentSnapshot(map[string]any{"updated_at": normalizeCanvasUpdatedAt(file.UpdatedAt, "")}),
		})
	}

	if syllabus != nil {
		syllabusIDStr := strconv.FormatInt(syllabus.ID, 10)
		syllabusHTML := syllabus.SyllabusBody
		syllabusSnapshot := map[string]any{"body": syllabus.SyllabusBody}
		courseContents = append(courseContents, provider.Content{
			ExternalID: "syllabus:" + syllabusIDStr,
			ExternalData: map[string]any{
				"content_id":   syllabus.ID,
				"updated_at":   time.Time{}.Format(time.RFC3339),
				"content_type": string(canvasContentTypeSyllabus),
			},
			HTML:        syllabusHTML,
			HTMLFetched: true,
			Snapshot:    syllabusSnapshot,
		})
	}

	hierarchyNodes, resourceMemberships := buildCanvasHierarchy(modules, courseContents, fileSyncItems)

	return provider.ContentSnapshot{
		ContentItems:        courseContents,
		Files:               fileSyncItems,
		HierarchyNodes:      hierarchyNodes,
		ResourceMemberships: resourceMemberships,
	}, nil
}

func buildCanvasHierarchy(
	modules []CanvasModuleResponse,
	contents []provider.Content,
	files []provider.File,
) ([]provider.HierarchyNode, []provider.ResourceMembership) {
	contentExternalIDs := make(map[string]string, len(contents))
	pageExternalIDs := make(map[string]string)
	for _, content := range contents {
		contentID, ok := stringifyCanvasID(content.ExternalData["content_id"])
		contentType, typeOK := content.ExternalData["content_type"].(string)
		if ok && typeOK {
			contentExternalIDs[contentType+":"+contentID] = content.ExternalID
		}
		if typeOK && contentType == string(canvasContentTypePage) && strings.HasPrefix(content.ExternalID, "page:") {
			pageExternalIDs[strings.TrimPrefix(content.ExternalID, "page:")] = content.ExternalID
		}
	}
	fileExternalIDs := make(map[int64]string, len(files))
	for _, file := range files {
		fileID, ok := file.ExternalData["file_id"]
		if !ok {
			continue
		}
		idString, ok := stringifyCanvasID(fileID)
		if ok {
			id, err := strconv.ParseInt(idString, 10, 64)
			if err != nil {
				continue
			}
			fileExternalIDs[id] = file.ExternalID
		}
	}

	nodes := make([]provider.HierarchyNode, 0, len(modules))
	placements := make([]provider.ResourceMembership, 0)
	for _, module := range modules {
		moduleExternalID := "module:" + strconv.FormatInt(module.ID, 10)
		nodes = append(nodes, provider.HierarchyNode{
			ExternalID:   moduleExternalID,
			Kind:         "module",
			Title:        module.Name,
			Position:     module.Position,
			ExternalData: map[string]any{"module_id": module.ID},
		})
		for _, item := range module.Items {
			resourceKind, resourceExternalID := canvasModuleItemResource(item, contentExternalIDs, pageExternalIDs, fileExternalIDs)
			// Only include module placements that resolve to locally synchronized resources.
			if resourceExternalID == "" {
				continue
			}
			externalData := map[string]any{
				"module_item_id": item.ID,
				"module_id":      module.ID,
				"type":           item.Type,
				"content_id":     item.ContentID,
				"title":          item.Title,
				"indent":         item.Indent,
			}
			if item.CompletionRequirement != nil {
				externalData["completion_requirement"] = map[string]any{
					"type":      item.CompletionRequirement.Type,
					"min_score": item.CompletionRequirement.MinScore,
				}
			}
			placements = append(placements, provider.ResourceMembership{
				ExternalID:          "module-item:" + strconv.FormatInt(item.ID, 10),
				HierarchyExternalID: moduleExternalID,
				ResourceKind:        resourceKind,
				ResourceExternalID:  resourceExternalID,
				Position:            item.Position,
				ExternalData:        externalData,
			})
		}
	}
	return nodes, placements
}

func canvasModuleItemResource(
	item CanvasModuleItemResponse,
	contentExternalIDs map[string]string,
	pageExternalIDs map[string]string,
	fileExternalIDs map[int64]string,
) (string, string) {
	slog.Info("canvasModuleItemResource called", "item", item)
	typeName := strings.ToLower(strings.TrimSpace(item.Type))
	if typeName == "file" {
		if item.ContentID == 0 {
			return "", ""
		}
		if externalID := fileExternalIDs[item.ContentID]; externalID != "" {
			return "file", externalID
		}
		return "", ""
	}
	contentTypeByModuleType := map[string]string{
		"page":             string(canvasContentTypePage),
		"wikipage":         string(canvasContentTypePage),
		"assignment":       string(canvasContentTypeAssignment),
		"discussion":       string(canvasContentTypeDiscussionTopic),
		"discussiontopic":  string(canvasContentTypeDiscussionTopic),
		"discussion_topic": string(canvasContentTypeDiscussionTopic),
		"quiz":             string(canvasContentTypeQuiz),
		"announcement":     string(canvasContentTypeAnnouncement),
	}
	contentType, supported := contentTypeByModuleType[typeName]
	if !supported {
		return "", ""
	}
	if contentType == string(canvasContentTypePage) {
		if externalID := pageExternalIDs[item.PageURL]; item.PageURL != "" && externalID != "" {
			return "content", externalID
		}
		return "", ""
	}
	if item.ContentID == 0 {
		return "", ""
	}
	if externalID := contentExternalIDs[contentType+":"+strconv.FormatInt(item.ContentID, 10)]; externalID != "" {
		return "content", externalID
	}
	return "", ""
}

func canvasContentSnapshot(externalData map[string]any) map[string]any {
	updatedAt, ok := externalData["updated_at"]
	if !ok {
		return nil
	}
	switch value := updatedAt.(type) {
	case time.Time:
		if value.IsZero() {
			return nil
		}
		return map[string]any{"updated_at": value.UTC().Format(time.RFC3339Nano)}
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil || parsed.IsZero() {
			return nil
		}
		return map[string]any{"updated_at": parsed.UTC().Format(time.RFC3339Nano)}
	default:
		return nil
	}
}

func canReuseCanvasSnapshot(snapshot map[string]any, updatedAt string) bool {
	previous, ok := snapshot["updated_at"].(string)
	if !ok || previous == "" || updatedAt == "" {
		return false
	}
	return previous == normalizedSnapshotTimestamp(updatedAt)
}

func normalizedSnapshotTimestamp(updatedAt string) string {
	parsed, err := time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil || parsed.IsZero() {
		return ""
	}
	return parsed.UTC().Format(time.RFC3339Nano)
}

type canvasCoursePermissionsResponse struct {
	ReadCourseContent bool `json:"read_course_content"`
}

func (p *Canvas) CanReadCourseContent(ctx context.Context, userID int64, course provider.Course) (bool, error) {
	canvasCourse, err := p.asCanvasCourse(course)
	if err != nil {
		return false, err
	}
	permissionsQuery := url.Values{"permissions": {"read_course_content"}}.Encode()
	response, status, err := fetchOneJSON[canvasCoursePermissionsResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/permissions?"+permissionsQuery)
	if status == http.StatusForbidden || status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return response.ReadCourseContent, nil
}

func (p *Canvas) UpdateContentHTML(ctx context.Context, userID int64, course provider.Course, content provider.ContentItem, html string) error {
	canvasCourse, err := p.asCanvasCourse(course)
	if err != nil {
		return err
	}
	canvasItem, err := p.asCanvasContent(content)
	if err != nil {
		return err
	}
	var path string
	var body map[string]any
	switch canvasItem.contentType {
	case canvasContentTypePage:
		path = "/api/v1/courses/" + canvasCourse.courseID + "/pages/page_id:" + canvasItem.contentID
		body = map[string]any{"wiki_page": map[string]any{"body": html}}
	case canvasContentTypeAssignment:
		path = "/api/v1/courses/" + canvasCourse.courseID + "/assignments/" + canvasItem.contentID
		body = map[string]any{"assignment": map[string]any{"description": html}}
	case canvasContentTypeAnnouncement, canvasContentTypeDiscussionTopic:
		path = "/api/v1/courses/" + canvasCourse.courseID + "/discussion_topics/" + canvasItem.contentID
		body = map[string]any{"message": html}
	case canvasContentTypeQuiz:
		path = "/api/v1/courses/" + canvasCourse.courseID + "/quizzes/" + canvasItem.contentID
		body = map[string]any{"quiz": map[string]any{"description": html}}
	case canvasContentTypeQuizQuestion:
		quizID, ok := stringifyCanvasID(content.ExternalData["quiz_id"])
		if !ok || quizID == "" {
			return apperr.Internal("Missing or invalid quiz ID in quiz-question mapping data")
		}
		path = "/api/v1/courses/" + canvasCourse.courseID + "/quizzes/" + quizID + "/questions/" + canvasItem.contentID
		body = map[string]any{"question": map[string]any{"question_text": html}}
	case canvasContentTypeSyllabus:
		path = "/api/v1/courses/" + canvasCourse.courseID
		body = map[string]any{"course": map[string]any{"syllabus_body": html}}
	default:
		return apperr.Validation("HTML file content cannot be updated through the Canvas content API")
	}
	return p.updateCanvasResource(ctx, userID, path, body)
}

func (p *Canvas) GetContentHTML(ctx context.Context, userID int64, course provider.Course, content provider.ContentItem) (string, error) {
	fetched, err := p.FetchContentItem(ctx, userID, course, content)
	return fetched.HTML, err
}

func (p *Canvas) FetchContentItem(ctx context.Context, userID int64, course provider.Course, content provider.ContentItem) (provider.Content, error) {
	canvasCourse, err := p.asCanvasCourse(course)
	if err != nil {
		return provider.Content{}, err
	}
	canvasItem, err := p.asCanvasContent(content)
	if err != nil {
		return provider.Content{}, err
	}
	var html string
	switch canvasItem.contentType {
	case canvasContentTypePage:
		page, err := fetchOne[PageResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/pages/page_id:"+canvasItem.contentID+"?include[]=body")
		if err != nil {
			return provider.Content{}, err
		}
		html = page.Body
		content.ExternalData["updated_at"] = page.UpdatedAt
	case canvasContentTypeAssignment:
		assignment, err := fetchOne[AssignmentResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/assignments/"+canvasItem.contentID)
		if err != nil {
			return provider.Content{}, err
		}
		html = assignment.Description
		content.ExternalData["updated_at"] = assignment.UpdatedAt
	case canvasContentTypeAnnouncement, canvasContentTypeDiscussionTopic:
		topic, err := fetchOne[DiscussionTopicResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/discussion_topics/"+canvasItem.contentID)
		if err != nil {
			return provider.Content{}, err
		}
		html = topic.Message
		content.ExternalData["updated_at"] = normalizeCanvasUpdatedAt(topic.LastReplyAt, topic.PostedAt)
	case canvasContentTypeQuiz:
		quiz, err := fetchOne[QuizResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/quizzes/"+canvasItem.contentID)
		if err != nil {
			return provider.Content{}, err
		}
		html = quiz.Description
		content.ExternalData["updated_at"] = quiz.UpdatedAt
	case canvasContentTypeQuizQuestion:
		quizID, ok := stringifyCanvasID(content.ExternalData["quiz_id"])
		if !ok || quizID == "" {
			return provider.Content{}, apperr.Internal("Missing or invalid quiz ID in quiz-question mapping data")
		}
		question, err := fetchOne[QuizQuestionResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/quizzes/"+quizID+"/questions/"+canvasItem.contentID)
		if err != nil {
			return provider.Content{}, err
		}
		html = question.QuestionText
		content.ExternalData["updated_at"] = question.UpdatedAt
	case canvasContentTypeSyllabus:
		course, err := fetchOne[SyllabusResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"?include[]=syllabus_body")
		if err != nil {
			return provider.Content{}, err
		}
		html = course.SyllabusBody
	case canvasContentTypeFile:
		fileID, ok := stringifyCanvasID(content.ExternalData["content_id"])
		if !ok || fileID == "" {
			return provider.Content{}, apperr.Internal("Missing or invalid file ID in HTML file mapping data")
		}
		file, err := fetchOne[CanvasFileResponse](p, ctx, userID, "/api/v1/courses/"+canvasCourse.courseID+"/files/"+fileID)
		if err != nil {
			return provider.Content{}, err
		}
		if file.MimeClass != "html" {
			return provider.Content{}, apperr.Validation("Content item is not an HTML file")
		}
		html, err = p.getFileHTML(ctx, userID, file.URL)
		if err != nil {
			return provider.Content{}, err
		}
	default:
		return provider.Content{}, apperr.Validation("Unsupported Canvas content type for HTML retrieval")
	}
	return provider.Content{ExternalID: content.ExternalID, ExternalData: content.ExternalData, HTML: html, HTMLFetched: true, Snapshot: canvasContentSnapshot(content.ExternalData)}, nil
}

type canvasContent struct {
	contentID   string
	contentType canvasContentType
}

func (p *Canvas) asCanvasContent(content provider.ContentItem) (canvasContent, error) {
	var contentID string
	switch v := content.ExternalData["content_id"].(type) {
	case string:
		contentID = v
	case int:
		contentID = strconv.Itoa(v)
	case int32:
		contentID = strconv.FormatInt(int64(v), 10)
	case int64:
		contentID = strconv.FormatInt(v, 10)
	case float64:
		if v != float64(int64(v)) {
			return canvasContent{}, apperr.Internal("Missing or invalid content ID in content mapping data")
		}
		contentID = strconv.FormatInt(int64(v), 10)
	default:
		return canvasContent{}, apperr.Internal("Missing or invalid content ID in content mapping data")
	}

	contentTypeStr, ok := content.ExternalData["content_type"].(string)
	if !ok {
		return canvasContent{}, apperr.Internal("Missing or invalid content type in content mapping data")
	}
	contentType, err := ParseCanvasContentType(contentTypeStr)
	if err != nil {
		return canvasContent{}, apperr.Internal("Invalid content type in content mapping data")
	}

	return canvasContent{
		contentID:   contentID,
		contentType: contentType,
	}, nil
}

type PageResponse struct {
	PageID    int    `json:"page_id"`
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Body      string `json:"body"`
}

type AssignmentResponse struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	UpdatedAt       string `json:"updated_at"`
	QuizID          *int64 `json:"quiz_id"`
	DiscussionTopic any    `json:"discussion_topic"`
}

type SyllabusResponse struct {
	ID           int64  `json:"id"`
	SyllabusBody string `json:"syllabus_body"`
}

type DiscussionTopicResponse struct {
	ID             int64  `json:"id"`
	Message        string `json:"message"`
	UpdatedAt      string
	LastReplyAt    string `json:"last_reply_at"`
	PostedAt       string `json:"posted_at"`
	IsAnnouncement bool   `json:"is_announcement"`
}

type AnnouncementResponse struct {
	ID          int64  `json:"id"`
	Message     string `json:"message"`
	UpdatedAt   string
	LastReplyAt string `json:"last_reply_at"`
	PostedAt    string `json:"posted_at"`
}

type CanvasFileResponse struct {
	ID          int64  `json:"id"`
	ContextType string `json:"context_type"`
	URL         string `json:"url"`
	DisplayName string `json:"display_name"`
	MimeClass   string `json:"mime_class"`
	Size        int64  `json:"size"`
	Locked      bool   `json:"locked"`
	Hidden      bool   `json:"hidden"`
	UpdatedAt   string `json:"updated_at"`
}

type QuizResponse struct {
	ID               int64  `json:"id"`
	Description      string `json:"description"`
	UpdatedAt        string `json:"updated_at"`
	Published        bool   `json:"published"`
	VersionNumber    int64  `json:"version_number"`
	Questions        []QuizQuestionResponse
	QuestionsFetched bool
}

type QuizQuestionResponse struct {
	ID           int64  `json:"id"`
	QuestionText string `json:"question_text"`
	QuizID       int64  `json:"quiz_id"`
	UpdatedAt    string
}

type CanvasModuleResponse struct {
	ID       int64                      `json:"id"`
	Name     string                     `json:"name"`
	Position int64                      `json:"position"`
	Items    []CanvasModuleItemResponse `json:"items"`
}

type CanvasModuleItemResponse struct {
	ID                    int64  `json:"id"`
	ModuleID              int64  `json:"module_id"`
	Position              int64  `json:"position"`
	Title                 string `json:"title"`
	Indent                int64  `json:"indent"`
	Type                  string `json:"type"`
	ContentID             int64  `json:"content_id"`
	PageURL               string `json:"page_url"`
	CompletionRequirement *struct {
		Type     string `json:"type"`
		MinScore int64  `json:"min_score,omitempty"`
	} `json:"completion_requirement"`
}

func (p *Canvas) getPages(ctx context.Context, userID int64, canvasCourseID string) ([]PageResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/pages?include[]=body&per_page=100"
	return fetchPaginated[PageResponse](p, ctx, userID, path, nil)
}

func (p *Canvas) getAssignments(ctx context.Context, userID int64, canvasCourseID string) ([]AssignmentResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/assignments?per_page=100"
	return fetchPaginated[AssignmentResponse](p, ctx, userID, path, func(assignment AssignmentResponse) (AssignmentResponse, bool) {
		// Skip quizzes and discussion topics, since they will be fetched elsewhere.

		if assignment.QuizID != nil {
			return AssignmentResponse{}, false
		}

		if assignment.DiscussionTopic != nil {
			return AssignmentResponse{}, false
		}

		return assignment, true
	})
}

func (p *Canvas) getDiscussionTopics(ctx context.Context, userID int64, canvasCourseID string) ([]DiscussionTopicResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/discussion_topics?per_page=100"
	return fetchPaginated[DiscussionTopicResponse](p, ctx, userID, path, func(topic DiscussionTopicResponse) (DiscussionTopicResponse, bool) {
		if topic.IsAnnouncement {
			return DiscussionTopicResponse{}, false
		}

		topic.UpdatedAt = normalizeCanvasUpdatedAt(topic.LastReplyAt, topic.PostedAt)
		return topic, true
	})
}

func (p *Canvas) getAnnouncements(ctx context.Context, userID int64, canvasCourseID string) ([]AnnouncementResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/discussion_topics?only_announcements=true&per_page=100"
	return fetchPaginated[AnnouncementResponse](p, ctx, userID, path, func(announcement AnnouncementResponse) (AnnouncementResponse, bool) {
		announcement.UpdatedAt = normalizeCanvasUpdatedAt(announcement.LastReplyAt, announcement.PostedAt)
		return announcement, true
	})
}

func (p *Canvas) getQuizzes(ctx context.Context, userID int64, canvasCourseID string, currentByExternalID map[string]provider.ContentItem) ([]QuizResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/quizzes?per_page=100"

	quizzes, err := fetchPaginated[QuizResponse](p, ctx, userID, path, func(quiz QuizResponse) (QuizResponse, bool) {
		quiz.UpdatedAt = normalizeCanvasUpdatedAt(quiz.UpdatedAt, "")
		return quiz, true
	})
	if err != nil {
		return nil, err
	}

	for i, quiz := range quizzes {
		if quiz.Published && hasQuizQuestionSnapshot(currentByExternalID, quiz.ID, quiz.VersionNumber) {
			quizIDString := strconv.FormatInt(quiz.ID, 10)
			for externalID, item := range currentByExternalID {
				if !strings.HasPrefix(externalID, "quiz_question:"+quizIDString+":") {
					continue
				}
				questionID, ok := stringifyCanvasID(item.ExternalData["content_id"])
				if !ok {
					continue
				}
				question, err := strconv.ParseInt(questionID, 10, 64)
				if err != nil {
					continue
				}
				quizzes[i].Questions = append(quizzes[i].Questions, QuizQuestionResponse{ID: question, QuizID: quiz.ID})
			}
			quizzes[i].QuestionsFetched = false
			continue
		}
		questions, err := p.getQuizQuestions(ctx, userID, canvasCourseID, quiz.ID)
		if err != nil {
			return nil, err
		}
		quizzes[i].Questions = questions
		quizzes[i].QuestionsFetched = true
	}

	return quizzes, nil
}

func hasQuizQuestionSnapshot(currentByExternalID map[string]provider.ContentItem, quizID, versionNumber int64) bool {
	quizIDString := strconv.FormatInt(quizID, 10)
	versionString := strconv.FormatInt(versionNumber, 10)
	quiz, exists := currentByExternalID["quiz:"+quizIDString]
	if !exists || canvasVersionString(quiz.Snapshot["question_snapshot_version"]) != versionString {
		return false
	}
	published, ok := quiz.Snapshot["published"].(bool)
	return ok && published
}

func canvasVersionString(value any) string {
	switch version := value.(type) {
	case string:
		return version
	case int:
		return strconv.Itoa(version)
	case int64:
		return strconv.FormatInt(version, 10)
	case float64:
		return strconv.FormatInt(int64(version), 10)
	default:
		return ""
	}
}

func (p *Canvas) getQuizQuestions(ctx context.Context, userID int64, canvasCourseID string, quizID int64) ([]QuizQuestionResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/quizzes/" + strconv.FormatInt(quizID, 10) + "/questions?per_page=100"

	questions, err := fetchPaginated[QuizQuestionResponse](p, ctx, userID, path, func(question QuizQuestionResponse) (QuizQuestionResponse, bool) {
		question.UpdatedAt = time.Time{}.Format(time.RFC3339)
		return question, true
	})
	if err != nil {
		return nil, err
	}

	return questions, nil
}

func (p *Canvas) getSyllabus(ctx context.Context, userID int64, canvasCourseID string) (*SyllabusResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "?include[]=syllabus_body"

	syllabus, err := fetchOne[SyllabusResponse](p, ctx, userID, path)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(syllabus.SyllabusBody) == "" {
		return nil, nil
	}

	return &syllabus, nil
}

func (p *Canvas) getFiles(ctx context.Context, userID int64, canvasCourseID string) ([]CanvasFileResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/files?per_page=100"
	return fetchPaginated[CanvasFileResponse](p, ctx, userID, path, nil)
}

func (p *Canvas) getModules(ctx context.Context, userID int64, canvasCourseID string) ([]CanvasModuleResponse, error) {
	path := "/api/v1/courses/" + canvasCourseID + "/modules?include[]=items&per_page=100"
	modules, err := fetchPaginated[CanvasModuleResponse](p, ctx, userID, path, nil)
	if err != nil {
		return nil, err
	}
	for i := range modules {
		// Canvas may return an empty embedded items array even when the module
		// contains items. Treat empty and omitted embedded items alike and query
		// the module-items endpoint to obtain the authoritative placement list.
		if len(modules[i].Items) > 0 {
			continue
		}
		itemsPath := "/api/v1/courses/" + canvasCourseID + "/modules/" + strconv.FormatInt(modules[i].ID, 10) + "/items?per_page=100"
		modules[i].Items, err = fetchPaginatedJSON[CanvasModuleItemResponse](p, ctx, userID, itemsPath)
		if err != nil {
			return nil, err
		}
	}
	return modules, nil
}

func (p *Canvas) getFileHTML(ctx context.Context, userID int64, fileURL string) (string, error) {
	resp, err := p.doAuthenticatedRequest(ctx, userID, CanvasRequest{
		URL:    fileURL,
		Body:   nil,
		Method: http.MethodGet,
	})
	if err != nil {
		return "", apperr.Internal("Failed to send HTTP request")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", apperr.Internal("Unexpected status code: " + resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", apperr.Internal("Failed to decode response body")
	}

	return string(body), nil
}

func normalizeCanvasUpdatedAt(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	if fallback != "" {
		return fallback
	}
	return time.Time{}.Format(time.RFC3339)
}

func parseCanvasUpdatedAt(updatedAt string) time.Time {
	parsedUpdatedAt, err := time.Parse(time.RFC3339, updatedAt)
	if err == nil {
		return parsedUpdatedAt
	}

	return time.Time{}
}
