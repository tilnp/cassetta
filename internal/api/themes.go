package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// The admin's themes (ADR-0035). Every operation is the admin's: a guest's themes never leave their browser.

func (s strictServer) GetThemes(context.Context, gen.GetThemesRequestObject) (gen.GetThemesResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) CreateTheme(context.Context, gen.CreateThemeRequestObject) (gen.CreateThemeResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) ChangeTheme(context.Context, gen.ChangeThemeRequestObject) (gen.ChangeThemeResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) DeleteTheme(context.Context, gen.DeleteThemeRequestObject) (gen.DeleteThemeResponseObject, error) {
	return nil, errs.ErrUnavailable
}

func (s strictServer) ChooseTheme(context.Context, gen.ChooseThemeRequestObject) (gen.ChooseThemeResponseObject, error) {
	return nil, errs.ErrUnavailable
}
