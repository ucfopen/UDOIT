package dashboard

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"rewritetest/internal/lms"
	"rewritetest/internal/shared/apperr"
	sharedAuth "rewritetest/internal/shared/auth"
	"rewritetest/internal/tenants"
	"rewritetest/internal/users"
)

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

type Course struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	ExternalID string `json:"externalId"`
}

type Tenant struct {
	ID          int64  `json:"id"`
	LMSProvider string `json:"lmsProvider"`
}

type Configuration struct {
	APIBaseURL string `json:"apiBaseUrl"`
	Version    string `json:"version"`
	Theme      struct {
		BackgroundColor string `json:"backgroundColor"`
		TextColor       string `json:"textColor"`
	} `json:"theme"`
}

type BootstrapResponse struct {
	User          User                      `json:"user"`
	Course        Course                    `json:"course"`
	Tenant        Tenant                    `json:"tenant"`
	Preferences   users.ResolvedPreferences `json:"preferences"`
	Labels        map[string]string         `json:"labels"`
	Configuration Configuration             `json:"configuration"`
}

type UserProvider interface {
	GetDashboardUser(context.Context, int64) (users.DashboardUser, error)
}

type CourseProvider interface {
	GetCourse(context.Context, int64) (lms.Course, error)
}

type TenantProvider interface {
	GetTenant(context.Context, int64) (tenants.Tenant, error)
}

type LabelProvider interface {
	GetLabels(context.Context, string) (map[string]string, error)
}

type Module struct {
	users         UserProvider
	courses       CourseProvider
	tenants       TenantProvider
	labels        LabelProvider
	authenticator interface{ WithAuth() gin.HandlerFunc }
	configuration Configuration
}

func New(
	users UserProvider,
	courses CourseProvider,
	tenants TenantProvider,
	labels LabelProvider,
	authenticator interface{ WithAuth() gin.HandlerFunc },
	apiBaseURL, version, backgroundColor, textColor string,
) *Module {
	configuration := Configuration{APIBaseURL: apiBaseURL, Version: version}
	configuration.Theme.BackgroundColor = backgroundColor
	configuration.Theme.TextColor = textColor
	if configuration.Theme.BackgroundColor == "" {
		configuration.Theme.BackgroundColor = "#ffffff"
	}
	if configuration.Theme.TextColor == "" {
		configuration.Theme.TextColor = "#000000"
	}
	return &Module{
		users: users, courses: courses, tenants: tenants, labels: labels,
		authenticator: authenticator, configuration: configuration,
	}
}

func (m *Module) RegisterRoutes(rg *gin.RouterGroup) {
	rg.Use(m.authenticator.WithAuth())
	rg.GET("/bootstrap", m.handleBootstrap)
}

func (m *Module) handleBootstrap(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	if principal.CourseID <= 0 {
		c.Error(apperr.New(apperr.CodeNotFound, "No course is associated with this session"))
		return
	}

	user, err := m.users.GetDashboardUser(c.Request.Context(), principal.AgentID)
	if err != nil {
		c.Error(err)
		return
	}
	course, err := m.courses.GetCourse(c.Request.Context(), principal.CourseID)
	if err != nil {
		c.Error(err)
		return
	}
	if course.TenantID != principal.TenantID {
		c.Error(apperr.New(apperr.CodeNotFound, "Course not found"))
		return
	}
	tenant, err := m.tenants.GetTenant(c.Request.Context(), principal.TenantID)
	if err != nil {
		c.Error(err)
		return
	}
	language := strings.TrimSpace(user.Preferences.Language)
	if language == "" {
		language = "en"
	}
	labels, err := m.labels.GetLabels(c.Request.Context(), language)
	if err != nil {
		c.Error(err)
		return
	}

	c.JSON(http.StatusOK, BootstrapResponse{
		User:          User{ID: user.ID, Username: user.Username, Name: user.Name},
		Course:        Course{ID: course.ID, Title: course.Title, ExternalID: course.ExternalID},
		Tenant:        Tenant{ID: tenant.ID, LMSProvider: tenant.LMSKey},
		Preferences:   user.Preferences,
		Labels:        labels,
		Configuration: m.configuration,
	})
}
