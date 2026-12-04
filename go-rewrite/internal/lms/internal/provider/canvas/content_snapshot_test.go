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
		case "/api/v1/courses/42/assignments", "/api/v1/courses/42/discussion_topics", "/api/v1/courses/42/quizzes", "/api/v1/courses/42/files", "/api/v1/courses/42/modules":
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
				case "/api/v1/courses/42/pages", "/api/v1/courses/42/assignments", "/api/v1/courses/42/discussion_topics", "/api/v1/courses/42/files", "/api/v1/courses/42/modules":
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

func TestGetContentBuildsModuleHierarchyAndMultipleMemberships(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses/42/pages":
			_, _ = w.Write([]byte(`[{"page_id":7,"url":"welcome","updated_at":"2026-10-23T12:00:00Z","body":"<p>body</p>"}]`))
		case "/api/v1/courses/42/files":
			_, _ = w.Write([]byte(`[{"id":34,"display_name":"guide.pdf","mime_class":"pdf","size":512,"url":"https://canvas.example/guide.pdf","updated_at":"2026-10-23T12:00:00Z"}]`))
		case "/api/v1/courses/42/modules":
			if r.URL.Query().Get("include[]") != "items" || r.URL.Query().Get("per_page") != "100" {
				t.Errorf("unexpected module listing query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"id":9,"name":"Week 1","position":2,"items":[{"id":91,"module_id":9,"position":1,"title":"Welcome","type":"Page","content_id":999,"page_url":"welcome"},{"id":92,"module_id":9,"position":2,"title":"Guide","type":"File","content_id":34,"completion_requirement":{"type":"must_view"}},{"id":93,"module_id":9,"position":3,"title":"Second guide link","type":"File","content_id":34},{"id":94,"module_id":9,"position":4,"title":"External reading","type":"ExternalUrl","external_url":"https://example.test/reading"},{"id":95,"module_id":9,"position":5,"title":"Week divider","type":"SubHeader"}]}]`))
		case "/api/v1/courses/42/assignments", "/api/v1/courses/42/discussion_topics", "/api/v1/courses/42/quizzes":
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
	}, nil)
	if err != nil {
		t.Fatalf("GetContent returned error: %v", err)
	}
	if len(result.HierarchyNodes) != 1 {
		t.Fatalf("hierarchy nodes = %+v, want one module", result.HierarchyNodes)
	}
	module := result.HierarchyNodes[0]
	if module.ExternalID != "module:9" || module.Kind != "module" || module.Title != "Week 1" || module.Position != 2 {
		t.Fatalf("module node = %+v, want module:9 titled Week 1 at position 2", module)
	}
	if len(result.ResourceMemberships) != 3 {
		t.Fatalf("resource memberships = %+v, want only three resolved resource placements", result.ResourceMemberships)
	}
	wantIDs := []string{"page:welcome", "file:34", "file:34"}
	for i, membership := range result.ResourceMemberships {
		if membership.HierarchyExternalID != "module:9" || membership.ResourceExternalID != wantIDs[i] {
			t.Errorf("membership[%d] = %+v, want module:9 -> %s", i, membership, wantIDs[i])
		}
		if membership.ExternalData["module_item_id"] != int64(91+i) {
			t.Errorf("membership[%d] provider data = %#v, want module item id %d", i, membership.ExternalData, 91+i)
		}
	}
	if result.ResourceMemberships[1].ExternalData["completion_requirement"].(map[string]any)["type"] != "must_view" {
		t.Fatalf("file placement provider data = %#v, want completion requirement preserved", result.ResourceMemberships[1].ExternalData)
	}
}

func TestCanvasModuleItemResourceMatchesTypeCaseInsensitively(t *testing.T) {
	tests := []struct {
		name         string
		typeName     string
		wantKind     string
		wantExternal string
	}{
		{name: "page title case", typeName: "Page", wantKind: "content", wantExternal: "page:welcome"},
		{name: "page lower case", typeName: "page", wantKind: "content", wantExternal: "page:welcome"},
		{name: "wiki page alias", typeName: "WikiPage", wantKind: "content", wantExternal: "page:welcome"},
		{name: "discussion topic", typeName: "DiscussionTopic", wantKind: "content", wantExternal: "discussion_topic:5"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, externalID := canvasModuleItemResource(CanvasModuleItemResponse{Type: test.typeName, ContentID: 7, PageURL: "welcome"}, map[string]string{
				"page:7": "page:welcome", "discussion_topic:7": "discussion_topic:5",
			}, map[string]string{"welcome": "page:welcome"}, nil)
			if kind != test.wantKind || externalID != test.wantExternal {
				t.Fatalf("resource = (%q, %q), want (%q, %q)", kind, externalID, test.wantKind, test.wantExternal)
			}
		})
	}
}

func TestGetContentFetchesModuleItemsWhenNotEmbedded(t *testing.T) {
	itemRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/courses/42/modules":
			_, _ = w.Write([]byte(`[{"id":9,"name":"Week 1","position":1,"items":[]}]`))
		case "/api/v1/courses/42/modules/9/items":
			itemRequests++
			_, _ = w.Write([]byte(`[{"id":91,"module_id":9,"position":1,"title":"Welcome","type":"Page","content_id":999,"page_url":"welcome"}]`))
		case "/api/v1/courses/42/pages":
			_, _ = w.Write([]byte(`[{"page_id":7,"url":"welcome","updated_at":"2026-10-23T12:00:00Z","body":"<p>body</p>"}]`))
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
	}, nil)
	if err != nil {
		t.Fatalf("GetContent returned error: %v", err)
	}
	if itemRequests != 1 {
		t.Fatalf("module item requests = %d, want 1", itemRequests)
	}
	if len(result.ResourceMemberships) != 1 || result.ResourceMemberships[0].ResourceExternalID != "page:welcome" {
		t.Fatalf("resource memberships = %+v, want fetched page placement", result.ResourceMemberships)
	}
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
