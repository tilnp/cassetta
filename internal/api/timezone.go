package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// TimezoneChanger changes the timezone in the background; services/timezone implements it.
type TimezoneChanger interface {
	Start(ctx context.Context, zone string) error
	Status() timezone.Status
}

func (s strictServer) SetTimezone(ctx context.Context, req gen.SetTimezoneRequestObject) (gen.SetTimezoneResponseObject, error) {
	if s.timezone == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	if err := s.timezone.Start(ctx, req.Body.Timezone); err != nil {
		return nil, err
	}
	// Running is what Start left; Status may already say ok for a small database.
	st := timezone.Status{State: timezone.StateRunning, Zone: req.Body.Timezone}
	return gen.SetTimezone202JSONResponse(rebuildStatus(st)), nil
}

// rebuildStatus is a timezone change's status in the API's form.
func rebuildStatus(st timezone.Status) gen.TimezoneRebuild {
	out := gen.TimezoneRebuild{State: gen.TimezoneRebuildState(st.State)}
	if st.Zone != "" {
		out.Zone = &st.Zone
	}
	return out
}
