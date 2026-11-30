package canvas

import (
	"context"
	"net/http"
	"net/http/httptest"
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
