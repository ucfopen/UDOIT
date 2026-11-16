package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"rewritetest/internal/auth"
	"rewritetest/internal/lms"
	sharedAuth "rewritetest/internal/shared/auth"
	"rewritetest/internal/shared/http/middleware"
	"rewritetest/internal/tenants"
	"rewritetest/internal/users"
)

type testAuthenticator struct{ principal sharedAuth.Principal }

func (a testAuthenticator) WithAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sharedAuth.SetPrincipal(c, a.principal)
		c.Next()
	}
}

type testUserProvider struct{ user users.DashboardUser }

func (p testUserProvider) GetDashboardUser(context.Context, int64) (users.DashboardUser, error) {
	return p.user, nil
}

type testCourseProvider struct{ course lms.Course }

func (p testCourseProvider) GetCourse(context.Context, int64) (lms.Course, error) {
	return p.course, nil
}

type testTenantProvider struct{ tenant tenants.Tenant }

func (p testTenantProvider) GetTenant(context.Context, int64) (tenants.Tenant, error) {
	return p.tenant, nil
}

type testLabelProvider struct{ labels map[string]string }

func (p testLabelProvider) GetLabels(context.Context, string) (map[string]string, error) {
	return p.labels, nil
}

func TestDashboardBootstrapReturnsLaunchContextAndResolvedSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := users.DashboardUser{
		ID: 17, Username: "canvas-user", Name: "Canvas User",
		Preferences: users.ResolvedPreferences{
			Theme: "dark", TextSpacing: 0, FontSize: "font-medium",
			FontFamily: "sans-serif", AlertTimeout: 5000, Language: "en",
		},
	}
	module := New(
		testUserProvider{user: user},
		testCourseProvider{course: lms.Course{ID: 42, TenantID: 7, Title: "Biology", ExternalID: "canvas-course-100"}},
		testTenantProvider{tenant: tenants.Tenant{ID: 7, LMSKey: "canvas"}},
		testLabelProvider{labels: map[string]string{"app.title": "UDOIT"}},
		testAuthenticator{principal: sharedAuth.Principal{AgentID: 17, TenantID: 7, CourseID: 42}},
		"https://tool.example", "1.2.3", "", "",
	)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	module.RegisterRoutes(router.Group("/api/dashboard"))
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard/bootstrap", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode bootstrap response: %v", err)
	}
	if payload["course"].(map[string]any)["id"] != float64(42) {
		t.Fatalf("bootstrap course = %#v, want course ID 42", payload["course"])
	}
	if payload["tenant"].(map[string]any)["lmsProvider"] != "canvas" {
		t.Fatalf("bootstrap tenant = %#v, want Canvas provider", payload["tenant"])
	}
	preferences := payload["preferences"].(map[string]any)
	if preferences["language"] != "en" || preferences["theme"] != "dark" {
		t.Fatalf("bootstrap preferences = %#v", preferences)
	}
	if payload["labels"].(map[string]any)["app.title"] != "UDOIT" {
		t.Fatalf("bootstrap labels = %#v", payload["labels"])
	}
	if payload["configuration"].(map[string]any)["apiBaseUrl"] != "https://tool.example" {
		t.Fatalf("bootstrap configuration = %#v", payload["configuration"])
	}
}

func TestDashboardBootstrapRejectsCourseFromAnotherTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module := New(
		testUserProvider{user: users.DashboardUser{ID: 17}},
		testCourseProvider{course: lms.Course{ID: 42, TenantID: 8}},
		testTenantProvider{tenant: tenants.Tenant{ID: 7, LMSKey: "canvas"}},
		testLabelProvider{labels: map[string]string{}},
		testAuthenticator{principal: sharedAuth.Principal{AgentID: 17, TenantID: 7, CourseID: 42}},
		"", "", "", "",
	)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	module.RegisterRoutes(router.Group("/api/dashboard"))
	request := httptest.NewRequest(http.MethodGet, "/api/dashboard/bootstrap", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("bootstrap status = %d, want %d: %s", response.Code, http.StatusNotFound, response.Body.String())
	}
}

var _ auth.Authenticator = testAuthenticator{}
