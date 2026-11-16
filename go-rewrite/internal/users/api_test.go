package users

import (
	"context"
	"testing"

	"rewritetest/internal/users/internal/domain"
	"rewritetest/internal/users/internal/infrastructure"
)

func TestGetDashboardUserResolvesPreferenceDefaults(t *testing.T) {
	user := domain.RehydrateUser(17, "canvas-user", "Canvas User", domain.Preferences{})
	repository := &infrastructure.MockUserRepository{
		GetByIDFunc: func(context.Context, int64) (*domain.User, error) {
			return &user, nil
		},
	}
	module := &Module{userRepository: repository}

	dashboardUser, err := module.GetDashboardUser(context.Background(), 17)
	if err != nil {
		t.Fatalf("GetDashboardUser returned error: %v", err)
	}
	if dashboardUser.Preferences.Theme != "light" || dashboardUser.Preferences.TextSpacing != 0 || dashboardUser.Preferences.Language != "en" {
		t.Fatalf("resolved preferences = %+v, want defaults", dashboardUser.Preferences)
	}
	if dashboardUser.Preferences.FontSize != "font-medium" || dashboardUser.Preferences.FontFamily != "sans-serif" || dashboardUser.Preferences.AlertTimeout != 5000 {
		t.Fatalf("resolved preferences = %+v, want defaults", dashboardUser.Preferences)
	}
}
