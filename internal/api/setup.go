package api

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/auth"
)

// Setup is the first-run setup; services/setup implements it.
type Setup interface {
	Complete(ctx context.Context) (bool, error)
	Run(ctx context.Context, lbUsername string) error
}

func (s strictServer) GetSetup(ctx context.Context, _ gen.GetSetupRequestObject) (gen.GetSetupResponseObject, error) {
	if s.setup == nil || s.auth == nil {
		return nil, errs.ErrUnavailable
	}
	done, err := s.setup.Complete(ctx)
	if err != nil {
		return nil, err
	}
	needed, err := s.auth.PasswordNeeded(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSetup200JSONResponse{Complete: done, PasswordNeeded: needed, SecureCookies: s.secureCookies}, nil
}

// SetFirstPassword sets the admin's password with the setup code and signs this browser in, as Login does.
func (s strictServer) SetFirstPassword(ctx context.Context, req gen.SetFirstPasswordRequestObject) (gen.SetFirstPasswordResponseObject, error) {
	if s.auth == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	is, err := s.auth.SetFirstPassword(ctx, clientKey(ctx), req.Body.Code, req.Body.Password)
	if err != nil {
		return nil, err
	}
	cookie := sessionCookie(s.secureCookies, is.Token, int(auth.AbsoluteTimeout/time.Second))
	return gen.SetFirstPassword200JSONResponse{
		Body:    gen.Session{Role: gen.Admin},
		Headers: gen.SetFirstPassword200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// RunSetup answers with the name as stored, which is as submitted.
func (s strictServer) RunSetup(ctx context.Context, req gen.RunSetupRequestObject) (gen.RunSetupResponseObject, error) {
	if s.setup == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	if err := s.setup.Run(ctx, req.Body.LbUsername); err != nil {
		return nil, err
	}
	return gen.RunSetup201JSONResponse{LbUsername: req.Body.LbUsername}, nil
}
