package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Setup is the first-run setup; services/setup implements it.
type Setup interface {
	Complete(ctx context.Context) (bool, error)
	Run(ctx context.Context, lbUsername string) error
}

func (s strictServer) GetSetup(ctx context.Context, _ gen.GetSetupRequestObject) (gen.GetSetupResponseObject, error) {
	if s.setup == nil {
		return nil, errs.ErrUnavailable
	}
	done, err := s.setup.Complete(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSetup200JSONResponse{Complete: done, SecureCookies: s.secureCookies}, nil
}

// SetFirstPassword sets the admin's password with the setup code. Until the server has one to compare with, it is unavailable.
func (s strictServer) SetFirstPassword(context.Context, gen.SetFirstPasswordRequestObject) (gen.SetFirstPasswordResponseObject, error) {
	return nil, errs.ErrUnavailable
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
