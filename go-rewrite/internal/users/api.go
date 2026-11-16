package users

import (
	"context"
	"rewritetest/internal/shared/apperr"
	"rewritetest/internal/users/internal/domain"
)

type ResolvedPreferences struct {
	Theme        string `json:"theme"`
	TextSpacing  int    `json:"textSpacing"`
	FontSize     string `json:"fontSize"`
	FontFamily   string `json:"fontFamily"`
	AlertTimeout int    `json:"alertTimeout"`
	Language     string `json:"language"`
}

type DashboardUser struct {
	ID          int64
	Username    string
	Name        string
	Preferences ResolvedPreferences
}

func (m *Module) CreateUser(ctx context.Context, username string, name string) (int64, error) {
	user, err := m.createUserUseCase.Execute(ctx, username, name)
	if err != nil {
		return 0, err
	}

	return user.ID(), nil
}

func (m *Module) GetDashboardUser(ctx context.Context, userID int64) (DashboardUser, error) {
	user, err := m.userRepository.GetByID(ctx, userID)
	if err != nil {
		return DashboardUser{}, err
	}
	if user == nil {
		return DashboardUser{}, apperr.New(apperr.CodeNotFound, "User not found")
	}
	preferences := user.Preferences().Resolve(domain.ResolvedPreferences{
		Theme: domain.ThemeLight, TextSpacing: 0, FontSize: "font-medium",
		FontFamily: "sans-serif", AlertTimeout: 5000, Language: "en",
	})
	return DashboardUser{
		ID: user.ID(), Username: user.Username(), Name: user.Name(),
		Preferences: ResolvedPreferences{
			Theme: string(preferences.Theme), TextSpacing: preferences.TextSpacing,
			FontSize: preferences.FontSize, FontFamily: preferences.FontFamily,
			AlertTimeout: preferences.AlertTimeout, Language: preferences.Language,
		},
	}, nil
}
