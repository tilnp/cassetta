package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Whether the admin's keyboard shortcuts are on (ADR-0036). Both operations are the admin's: a guest's choice never leaves their browser.

func (s strictServer) GetKeyboardShortcuts(ctx context.Context, _ gen.GetKeyboardShortcutsRequestObject) (gen.GetKeyboardShortcutsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	on, err := s.settings.Shortcuts(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetKeyboardShortcuts200JSONResponse{Enabled: on}, nil
}

func (s strictServer) SetKeyboardShortcuts(ctx context.Context, req gen.SetKeyboardShortcutsRequestObject) (gen.SetKeyboardShortcutsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	on, err := s.settings.SetShortcuts(ctx, req.Body.Enabled)
	if err != nil {
		return nil, err
	}
	return gen.SetKeyboardShortcuts200JSONResponse{Enabled: on}, nil
}
