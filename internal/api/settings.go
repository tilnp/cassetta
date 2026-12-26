package api

import (
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
)

// SettingsService reads and changes the admin's settings; services/settings implements it.
type SettingsService interface {
	Read(ctx context.Context) (settings.Settings, error)
	SetGuestAccess(ctx context.Context, in settings.GuestAccessInput) (settings.GuestAccess, error)
	SetSyncSchedule(ctx context.Context, s settings.SyncSchedule) (settings.SyncSchedule, error)
	SetCoverArt(ctx context.Context, on bool) (bool, error)
}

func (s strictServer) GetSettings(ctx context.Context, _ gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	// The status first: a change that ends in between then gives its new zone, still "running", and the client asks
	// again. The other way round the old zone would come with "ok", and the client would keep it.
	rebuild := timezone.Status{State: timezone.StateIdle}
	if s.timezone != nil {
		rebuild = s.timezone.Status()
	}
	st, err := s.settings.Read(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetSettings200JSONResponse{
		Timezone: st.Timezone, TimezoneRebuild: rebuildStatus(rebuild), GuestAccess: guestAccessOut(st.GuestAccess),
		SyncSchedule: scheduleOut(st.SyncSchedule), CoverArt: gen.CoverArt{Enabled: st.CoverArt},
	}
	if st.LBUsername != "" {
		out.LbUsername = &st.LBUsername
	}
	return out, nil
}

func (s strictServer) SetGuestAccess(ctx context.Context, req gen.SetGuestAccessRequestObject) (gen.SetGuestAccessResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	rw := rewindIn(req.Body.Rewind)
	in := settings.GuestAccessInput{Heatmap: &req.Body.Heatmap, ShowMore: &req.Body.ShowMore, Rewind: &rw}
	if req.Body.Timeframes != nil {
		in.Timeframes = make([]string, len(req.Body.Timeframes))
		for i, k := range req.Body.Timeframes {
			in.Timeframes[i] = string(k)
		}
	}
	ga, err := s.settings.SetGuestAccess(ctx, in)
	if err != nil {
		return nil, err
	}
	return gen.SetGuestAccess200JSONResponse(guestAccessOut(ga)), nil
}

func guestAccessOut(ga settings.GuestAccess) gen.GuestAccess {
	return gen.GuestAccess{Timeframes: kindsOut(ga.Timeframes), Heatmap: ga.Heatmap, ShowMore: ga.ShowMore, Rewind: rewindOut(ga.Rewind)}
}

func rewindIn(r gen.GuestRewind) rewind.Access {
	kind := func(k gen.GuestRewindKind) rewind.KindAccess {
		return rewind.KindAccess{Enabled: k.Enabled, Reach: rewind.Reach{All: k.Unlimited, Previous: k.Lookback}}
	}
	return rewind.Access{
		Year: kind(r.Year), Month: kind(r.Month), Week: kind(r.Week), AllTime: r.AllTime, SingleDays: r.SingleDays, ListeningHabits: r.ListeningHabits,
	}
}

func rewindOut(a rewind.Access) gen.GuestRewind {
	kind := func(k rewind.KindAccess) gen.GuestRewindKind {
		return gen.GuestRewindKind{Enabled: k.Enabled, Unlimited: k.All, Lookback: k.Previous}
	}
	return gen.GuestRewind{
		Year: kind(a.Year), Month: kind(a.Month), Week: kind(a.Week), AllTime: a.AllTime, SingleDays: a.SingleDays, ListeningHabits: a.ListeningHabits,
	}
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

func (s strictServer) SetCoverArt(ctx context.Context, req gen.SetCoverArtRequestObject) (gen.SetCoverArtResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	on, err := s.settings.SetCoverArt(ctx, req.Body.Enabled)
	if err != nil {
		return nil, err
	}
	return gen.SetCoverArt200JSONResponse{Enabled: on}, nil
}
