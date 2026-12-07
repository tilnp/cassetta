package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// SettingsService reads and changes the admin's settings; services/settings implements it.
type SettingsService interface {
	Read(ctx context.Context) (settings.Settings, error)
	SetGuestTimeframes(ctx context.Context, kinds []string) ([]timeframe.Kind, error)
	SetSyncSchedule(ctx context.Context, s settings.SyncSchedule) (settings.SyncSchedule, error)
}

func (s strictServer) GetSettings(ctx context.Context, _ gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	st, err := s.settings.Read(ctx)
	if err != nil {
		return nil, err
	}
	rebuild := timezone.Status{State: timezone.StateIdle}
	if s.timezone != nil {
		rebuild = s.timezone.Status()
	}
	out := gen.GetSettings200JSONResponse{
		Timezone: st.Timezone, TimezoneRebuild: rebuildStatus(rebuild), GuestTimeframes: kindsOut(st.GuestTimeframes),
		SyncSchedule: scheduleOut(st.SyncSchedule),
	}
	if st.LBUsername != "" {
		out.LbUsername = &st.LBUsername
	}
	return out, nil
}

func (s strictServer) SetGuestTimeframes(ctx context.Context, req gen.SetGuestTimeframesRequestObject) (gen.SetGuestTimeframesResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	in := make([]string, len(req.Body.GuestTimeframes))
	for i, k := range req.Body.GuestTimeframes {
		in[i] = string(k)
	}
	if req.Body.GuestTimeframes == nil {
		in = nil
	}
	kinds, err := s.settings.SetGuestTimeframes(ctx, in)
	if err != nil {
		return nil, err
	}
	return gen.SetGuestTimeframes200JSONResponse{GuestTimeframes: kindsOut(kinds)}, nil
}

// kindsOut is a list of timeframe kinds in the API's form; never nil (an empty list is [], not null).
func kindsOut(ks []timeframe.Kind) []gen.TimeframeKind {
	out := make([]gen.TimeframeKind, len(ks))
	for i, k := range ks {
		out[i] = gen.TimeframeKind(k)
	}
	return out
}

func (s strictServer) SetSyncSchedule(ctx context.Context, req gen.SetSyncScheduleRequestObject) (gen.SetSyncScheduleResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	sch, err := s.settings.SetSyncSchedule(ctx, settings.SyncSchedule{
		Enabled: req.Body.Enabled, IntervalHours: int(req.Body.IntervalHours),
	})
	if err != nil {
		return nil, err
	}
	return gen.SetSyncSchedule200JSONResponse(scheduleOut(sch)), nil
}

func scheduleOut(s settings.SyncSchedule) gen.SyncSchedule {
	return gen.SyncSchedule{Enabled: s.Enabled, IntervalHours: gen.SyncScheduleIntervalHours(s.IntervalHours)}
}
