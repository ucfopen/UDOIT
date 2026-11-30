package canvas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"rewritetest/internal/lms/internal/provider"
)

func TestGetContentFetchesPageBodiesInListing(t *testing.T) {
	const updatedAt = "2026-10-23T12:00:00Z"
	pageBodyRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses/42/pages":
			if r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("include[]") != "body" {
				t.Errorf("unexpected page listing query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"page_id":7,"url":"welcome","updated_at":"` + updatedAt + `","body":"<p>body from listing</p>"}]`))
		case "/api/v1/courses/42/pages/page_id:7":
			pageBodyRequests++
			_, _ = w.Write([]byte(`{"page_id":7,"url":"welcome","updated_at":"` + updatedAt + `","body":"<p>body</p>"}`))
		case "/api/v1/courses/42/assignments", "/api/v1/courses/42/discussion_topics", "/api/v1/courses/42/quizzes", "/api/v1/courses/42/files":
			_, _ = w.Write([]byte(`[]`))
		case "/api/v1/courses/42":
			_, _ = w.Write([]byte(`{"id":42,"syllabus_body":""}`))
		default:
			t.Errorf("unexpected Canvas request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	canvasProvider := newReplacementTestCanvas(t, server)
	result, err := canvasProvider.GetContent(context.Background(), 17, provider.Course{
		ExternalData: map[string]any{"course_id": "42"},
	}, []provider.ContentItem{{
		ExternalID: "page:welcome",
		Snapshot:   map[string]any{"updated_at": updatedAt},
	}})
	if err != nil {
		t.Fatalf("GetContent returned error: %v", err)
	}
	if pageBodyRequests != 0 {
		t.Fatalf("requested page body separately %d times, want it from the listing", pageBodyRequests)
	}
	if len(result.ContentItems) != 1 {
		t.Fatalf("content items = %+v, want the complete single-item listing", result.ContentItems)
	}
	page := result.ContentItems[0]
	if page.ExternalID != "page:welcome" || !page.HTMLFetched || page.HTML != "<p>body from listing</p>" {
		t.Fatalf("content item = %+v, want HTML from the listing with HTMLFetched=true", page)
	}
	if page.Snapshot["updated_at"] != updatedAt {
		t.Fatalf("snapshot = %v, want updated_at %q", page.Snapshot, updatedAt)
	}
}

func TestGetContentUsesPublishedQuizVersionToSkipQuestions(t *testing.T) {
	for _, test := range []struct {
		name             string
		published        bool
		version          int64
		questionSnapshot map[string]any
		wantFetch        bool
	}{
		{
			name:      "same published version skips question fetch",
			published: true,
			version:   4,
			questionSnapshot: map[string]any{
				"question_snapshot_version": int64(4),
				"published":                 true,
			},
		},
		{
			name:      "changed version fetches questions",
			published: true,
			version:   5,
			questionSnapshot: map[string]any{
				"question_snapshot_version": int64(4),
				"published":                 true,
			},
			wantFetch: true,
		},
		{
			name:      "unpublished quiz fetches questions",
			published: false,
			version:   4,
			questionSnapshot: map[string]any{
				"question_snapshot_version": int64(4),
				"published":                 true,
			},
			wantFetch: true,
		},
		{
			name:      "missing question snapshot fetches questions",
			published: true,
			version:   4,
			wantFetch: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			questionRequests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/courses/42/quizzes":
					_, _ = w.Write([]byte(`[{"id":11,"description":"quiz description","updated_at":"2026-10-23T12:00:00Z","published":` + boolJSON(test.published) + `,"version_number":` + strconv.FormatInt(test.version, 10) + `}]`))
				case "/api/v1/courses/42/quizzes/11/questions":
					questionRequests++
					_, _ = w.Write([]byte(`[{"id":12,"quiz_id":11,"question_text":"question text"}]`))
				case "/api/v1/courses/42/pages", "/api/v1/courses/42/assignments", "/api/v1/courses/42/discussion_topics", "/api/v1/courses/42/files":
					_, _ = w.Write([]byte(`[]`))
				case "/api/v1/courses/42":
					_, _ = w.Write([]byte(`{"id":42,"syllabus_body":""}`))
				default:
					t.Errorf("unexpected Canvas request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			quizSnapshot := map[string]any{"published": true}
			if test.questionSnapshot != nil {
				quizSnapshot["question_snapshot_version"] = int64(4)
			}
			currentContent := []provider.ContentItem{{
				ID:         101,
				ExternalID: "quiz:11",
				ExternalData: map[string]any{
					"content_id":   int64(11),
					"content_type": "quiz",
					"updated_at":   "2026-10-23T12:00:00Z",
				},
				Snapshot: quizSnapshot,
			}}
			if test.questionSnapshot != nil {
				currentContent = append(currentContent, provider.ContentItem{
					ID:         102,
					ExternalID: "quiz_question:11:12",
					ExternalData: map[string]any{
						"content_id":   int64(12),
						"content_type": "quiz_question",
						"quiz_id":      int64(11),
						"updated_at":   "0001-01-01T00:00:00Z",
					},
					Snapshot: test.questionSnapshot,
				})
			}

			canvasProvider := newReplacementTestCanvas(t, server)
			result, err := canvasProvider.GetContent(context.Background(), 17, provider.Course{
				ExternalData: map[string]any{"course_id": "42"},
			}, currentContent)
			if err != nil {
				t.Fatalf("GetContent returned error: %v", err)
			}
			if got := questionRequests > 0; got != test.wantFetch {
				t.Fatalf("fetched quiz questions = %t, want %t (requests=%d)", got, test.wantFetch, questionRequests)
			}
			var question *provider.Content
			for i := range result.ContentItems {
				if result.ContentItems[i].ExternalID == "quiz_question:11:12" {
					question = &result.ContentItems[i]
					break
				}
			}
			if question == nil {
				t.Fatalf("quiz question missing from complete content listing: %+v", result.ContentItems)
			}
			if question.HTMLFetched != test.wantFetch {
				t.Fatalf("question HTMLFetched = %t, want %t", question.HTMLFetched, test.wantFetch)
			}
		})
	}
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
