package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/theme"
)

// The admin's themes (ADR-0035). Every operation is the admin's: a guest's themes never leave their browser.

func (s strictServer) GetThemes(ctx context.Context, _ gen.GetThemesRequestObject) (gen.GetThemesResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	t, err := s.settings.Themes(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetThemes200JSONResponse(themesOut(t)), nil
}

func (s strictServer) CreateTheme(ctx context.Context, req gen.CreateThemeRequestObject) (gen.CreateThemeResponseObject, error) {
	if err := s.themeBody(req.Body != nil); err != nil {
		return nil, err
	}
	t, err := s.settings.CreateTheme(ctx, req.Body.Name, themeColorsIn(req.Body.Colors))
	if err != nil {
		return nil, err
	}
	return gen.CreateTheme201JSONResponse(themesOut(t)), nil
}

func (s strictServer) ChangeTheme(ctx context.Context, req gen.ChangeThemeRequestObject) (gen.ChangeThemeResponseObject, error) {
	if err := s.themeBody(req.Body != nil); err != nil {
		return nil, err
	}
	t, err := s.settings.ChangeTheme(ctx, req.ThemeId, req.Body.Name, themeColorsIn(req.Body.Colors))
	if err != nil {
		return nil, err
	}
	return gen.ChangeTheme200JSONResponse(themesOut(t)), nil
}

func (s strictServer) DeleteTheme(ctx context.Context, req gen.DeleteThemeRequestObject) (gen.DeleteThemeResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	t, err := s.settings.DeleteTheme(ctx, req.ThemeId)
	if err != nil {
		return nil, err
	}
	return gen.DeleteTheme200JSONResponse(themesOut(t)), nil
}

func (s strictServer) ChooseTheme(ctx context.Context, req gen.ChooseThemeRequestObject) (gen.ChooseThemeResponseObject, error) {
	if err := s.themeBody(req.Body != nil); err != nil {
		return nil, err
	}
	t, err := s.settings.ChooseTheme(ctx, req.Body.Theme)
	if err != nil {
		return nil, err
	}
	return gen.ChooseTheme200JSONResponse(themesOut(t)), nil
}

// themeBody refuses a change without the service or without a body; the validator requires the body, so the second is never reached.
func (s strictServer) themeBody(sent bool) error {
	if s.settings == nil {
		return errs.ErrUnavailable
	}
	if !sent {
		return &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	return nil
}

func themesOut(t theme.Themes) gen.Themes {
	out := gen.Themes{Own: make([]gen.OwnTheme, len(t.Own))}
	if t.Active != "" {
		out.Active = &t.Active
	}
	for i, o := range t.Own {
		out.Own[i] = gen.OwnTheme{Id: o.ID, Name: o.Name, Colors: themeColorsOut(o.Colors)}
	}
	return out
}

func themeColorsIn(c gen.ThemeColors) theme.Colors {
	return theme.Colors{Background: c.Background, Surface: c.Surface, Border: c.Border, Text: c.Text, MutedText: c.MutedText, Accent: c.Accent}
}

func themeColorsOut(c theme.Colors) gen.ThemeColors {
	return gen.ThemeColors{Background: c.Background, Surface: c.Surface, Border: c.Border, Text: c.Text, MutedText: c.MutedText, Accent: c.Accent}
}
