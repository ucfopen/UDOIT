package lms

import (
	"context"
	"errors"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"rewritetest/internal/lms/internal/provider"
	"rewritetest/internal/lms/internal/record"
	"rewritetest/internal/lms/internal/storage"
	"rewritetest/internal/shared/auth"
)

func TestSynchronizeCourseDeletesContentMissingFromLMS(t *testing.T) {
	contents := []record.Content{
		{ID: 11, CourseID: 42, ExternalID: "page:removed"},
		{ID: 12, CourseID: 42, ExternalID: "page:retained"},
	}
	var deleted []int64
	result := providerContentResult{
		snapshot: provider.ContentSnapshot{ContentItems: []provider.Content{{ExternalID: "page:retained", HTML: "retained"}}},
	}
	store := synchronizationStore(contents, &contents, &deleted)
	service := synchronizationService(t, store, result)

	_, err := service.SynchronizeCourse(context.Background(), testPrincipal(), 42, nil)
	if err != nil {
		t.Fatalf("SynchronizeCourse returned error: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != 11 {
		t.Fatalf("deleted content IDs = %v, want [11]", deleted)
	}
	if len(contents) != 1 || contents[0].ID != 12 {
		t.Fatalf("remaining content items = %+v, want retained item 12", contents)
	}
}

func TestSynchronizeCourseDoesNotDeleteContentWhenLMSFetchFails(t *testing.T) {
	contents := []record.Content{{ID: 11, CourseID: 42, ExternalID: "page:existing"}}
	var deleted []int64
	result := providerContentResult{err: errors.New("LMS unavailable")}
	store := synchronizationStore(contents, &contents, &deleted)
	service := synchronizationService(t, store, result)

	if _, err := service.SynchronizeCourse(context.Background(), testPrincipal(), 42, nil); err == nil {
		t.Fatal("SynchronizeCourse returned nil error, want LMS fetch failure")
	}
	if len(deleted) != 0 {
		t.Fatalf("deleted content IDs = %v, want none", deleted)
	}
	if len(contents) != 1 || contents[0].ID != 11 {
		t.Fatalf("content items after failed synchronization = %+v, want existing item retained", contents)
	}
}

func TestSynchronizeCoursePassesThroughHierarchyAndMemberships(t *testing.T) {
	contents := []record.Content{{ID: 12, CourseID: 42, ExternalID: "page:welcome"}}
	var deleted []int64
	result := providerContentResult{
		snapshot: provider.ContentSnapshot{
			ContentItems: []provider.Content{{ExternalID: "page:welcome", HTML: "welcome"}},
			HierarchyNodes: []provider.HierarchyNode{{
				ExternalID: "module:9", Kind: "module", Title: "Week 1", Position: 2,
			}},
			ResourceMemberships: []provider.ResourceMembership{{
				ExternalID:          "module-item:91",
				HierarchyExternalID: "module:9", ResourceKind: "content", ResourceExternalID: "page:welcome",
				Position: 1, ExternalData: map[string]any{"module_item_id": int64(91)},
			}},
		},
	}
	store := synchronizationStore(contents, &contents, &deleted)
	var persistedNodes []record.HierarchyNode
	var persistedMemberships []record.ResourceMembership
	store.SyncHierarchyFunc = func(_ context.Context, courseID int64, nodes []record.HierarchyNode, memberships []record.ResourceMembership) error {
		if courseID != 42 {
			t.Errorf("hierarchy sync course ID = %d, want 42", courseID)
		}
		persistedNodes = append([]record.HierarchyNode(nil), nodes...)
		persistedMemberships = append([]record.ResourceMembership(nil), memberships...)
		return nil
	}
	service := synchronizationService(t, store, result)

	synchronized, err := service.SynchronizeCourse(context.Background(), testPrincipal(), 42, nil)
	if err != nil {
		t.Fatalf("SynchronizeCourse returned error: %v", err)
	}
	if len(synchronized.HierarchyNodes) != 1 || synchronized.HierarchyNodes[0].ExternalID != "module:9" {
		t.Fatalf("hierarchy nodes = %+v, want module:9", synchronized.HierarchyNodes)
	}
	if len(synchronized.ResourceMemberships) != 1 {
		t.Fatalf("resource memberships = %+v, want one", synchronized.ResourceMemberships)
	}
	membership := synchronized.ResourceMemberships[0]
	if membership.HierarchyExternalID != "module:9" || membership.ResourceExternalID != "page:welcome" || membership.ExternalData["module_item_id"] != int64(91) {
		t.Fatalf("membership = %+v, want original hierarchy, resource, and provider data", membership)
	}
	if len(persistedNodes) != 1 || persistedNodes[0].CourseID != 42 || persistedNodes[0].ExternalID != "module:9" {
		t.Fatalf("persisted hierarchy nodes = %+v, want course 42 module:9", persistedNodes)
	}
	if len(persistedMemberships) != 1 || persistedMemberships[0].ExternalID != "module-item:91" || persistedMemberships[0].CourseID != 42 {
		t.Fatalf("persisted memberships = %+v, want course 42 module-item:91", persistedMemberships)
	}
}

func TestSynchronizeCoursePersistsEmptyHierarchySnapshot(t *testing.T) {
	contents := []record.Content{{ID: 12, CourseID: 42, ExternalID: "page:welcome"}}
	var deleted []int64
	store := synchronizationStore(contents, &contents, &deleted)
	called := false
	store.SyncHierarchyFunc = func(_ context.Context, courseID int64, nodes []record.HierarchyNode, memberships []record.ResourceMembership) error {
		called = true
		if courseID != 42 || len(nodes) != 0 || len(memberships) != 0 {
			t.Errorf("SyncHierarchy(%d, nodes=%v, memberships=%v), want empty snapshot for course 42", courseID, nodes, memberships)
		}
		return nil
	}
	service := synchronizationService(t, store, providerContentResult{
		snapshot: provider.ContentSnapshot{ContentItems: []provider.Content{{ExternalID: "page:welcome"}}},
	})

	if _, err := service.SynchronizeCourse(context.Background(), testPrincipal(), 42, nil); err != nil {
		t.Fatalf("SynchronizeCourse returned error: %v", err)
	}
	if !called {
		t.Fatal("SyncHierarchy was not called for empty provider hierarchy snapshot")
	}
}

func TestSynchronizeCourseReturnsHierarchyPersistenceError(t *testing.T) {
	contents := []record.Content{{ID: 12, CourseID: 42, ExternalID: "page:welcome"}}
	var deleted []int64
	store := synchronizationStore(contents, &contents, &deleted)
	wantErr := errors.New("hierarchy persistence failed")
	store.SyncHierarchyFunc = func(context.Context, int64, []record.HierarchyNode, []record.ResourceMembership) error {
		return wantErr
	}
	service := synchronizationService(t, store, providerContentResult{
		snapshot: provider.ContentSnapshot{ContentItems: []provider.Content{{ExternalID: "page:welcome"}}},
	})

	if _, err := service.SynchronizeCourse(context.Background(), testPrincipal(), 42, nil); !errors.Is(err, wantErr) {
		t.Fatalf("SynchronizeCourse error = %v, want %v", err, wantErr)
	}
}

type providerContentResult struct {
	snapshot provider.ContentSnapshot
	err      error
}

type synchronizationProvider struct {
	result providerContentResult
}

func (s synchronizationProvider) Type() string                               { return "test" }
func (s synchronizationProvider) ValidateConfiguration(map[string]any) error { return nil }
func (s synchronizationProvider) CourseFromLaunch(jwt.MapClaims) (provider.Course, error) {
	return provider.Course{}, nil
}

func (s synchronizationProvider) CanReadCourseContent(context.Context, int64, provider.Course) (bool, error) {
	return true, nil
}

func (s synchronizationProvider) GetContent(context.Context, int64, provider.Course, []provider.ContentItem) (provider.ContentSnapshot, error) {
	return s.result.snapshot, s.result.err
}

func (s synchronizationProvider) GetContentHTML(context.Context, int64, provider.Course, provider.ContentItem) (string, error) {
	return "", nil
}

func (s synchronizationProvider) FetchContentItem(context.Context, int64, provider.Course, provider.ContentItem) (provider.Content, error) {
	return provider.Content{}, nil
}

func (s synchronizationProvider) UpdateContentHTML(context.Context, int64, provider.Course, provider.ContentItem, string) error {
	return nil
}

func (s synchronizationProvider) ResolveFileReferences(context.Context, provider.Course, []provider.Reference, []provider.File) ([]provider.ResolvedReference, error) {
	return nil, nil
}

func (s synchronizationProvider) RevertFileReplacement(context.Context, int64, provider.Course, provider.File, provider.File) error {
	return nil
}

func (s synchronizationProvider) BeginFileUpload(context.Context, int64, provider.Course, provider.File, string, int64) (provider.UploadTarget, error) {
	return provider.UploadTarget{}, nil
}

func (s synchronizationProvider) CompleteFileUpload(context.Context, int64, provider.Course, provider.File, string, map[string]any) (provider.UploadedFile, error) {
	return provider.UploadedFile{}, nil
}

func (s synchronizationProvider) BeginAuthentication(context.Context, int64, int64, string) (provider.AuthChallenge, error) {
	return provider.AuthChallenge{}, nil
}

func (s synchronizationProvider) CompleteAuthentication(context.Context, record.AuthAttempt, jwt.MapClaims, string) (string, error) {
	return "", nil
}

func synchronizationStore(contents []record.Content, remaining *[]record.Content, deleted *[]int64) *storage.MockStore {
	return &storage.MockStore{
		CourseByIDFunc: func(_ context.Context, id int64) (record.Course, bool, error) {
			return record.Course{ID: id, TenantID: 7}, true, nil
		},
		ContentByCourseFunc: func(context.Context, int64) ([]record.Content, error) {
			return append([]record.Content(nil), contents...), nil
		},
		ProviderConfigurationFunc: func(_ context.Context, tenantID int64) (record.ProviderConfiguration, bool, error) {
			return record.ProviderConfiguration{TenantID: tenantID, LMSKey: "test"}, true, nil
		},
		UpsertContentFunc: func(_ context.Context, persisted []record.Content) ([]record.Content, error) {
			return persisted, nil
		},
		DeleteContentByIDsFunc: func(_ context.Context, ids []int64) error {
			*deleted = append(*deleted, ids...)
			removed := make(map[int64]struct{}, len(ids))
			for _, id := range ids {
				removed[id] = struct{}{}
			}
			kept := (*remaining)[:0]
			for _, item := range *remaining {
				if _, ok := removed[item.ID]; !ok {
					kept = append(kept, item)
				}
			}
			*remaining = kept
			return nil
		},
		SyncFilesFunc: func(context.Context, int64, []record.FileSync) error { return nil },
		FilesByCourseFunc: func(context.Context, int64) ([]record.File, error) {
			return []record.File{}, nil
		},
	}
}

func synchronizationService(t *testing.T, store *storage.MockStore, result providerContentResult) *Service {
	t.Helper()
	service, err := NewService(Config{
		Store: store, AuthAttempts: &storage.MockRepositories{},
		ProviderFactories: map[string]provider.Factory{
			"test": func(map[string]any, string, provider.CredentialRepository, provider.AuthAttemptRepository) (provider.Provider, error) {
				return synchronizationProvider{result: result}, nil
			},
		},
	})
	if err != nil {
		t.Fatalf("NewService returned error: %v", err)
	}
	return service
}

func testPrincipal() auth.Principal {
	return auth.Principal{AgentID: 17, TenantID: 7}
}
