package api

import (
	"cmp"
	"context"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/theme"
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
	SetRewindCards(ctx context.Context, off []string) ([]settings.RewindCard, error)
	Themes(ctx context.Context) (theme.Themes, error)
	CreateTheme(ctx context.Context, name string, colors theme.Colors) (theme.Themes, error)
	ChangeTheme(ctx context.Context, id, name string, colors theme.Colors) (theme.Themes, error)
	DeleteTheme(ctx context.Context, id string) (theme.Themes, error)
	ChooseTheme(ctx context.Context, id string) (theme.Themes, error)
	Shortcuts(ctx context.Context) (bool, error)
	SetShortcuts(ctx context.Context, on bool) (bool, error)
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
		SyncSchedule: scheduleOut(st.SyncSchedule), CoverArt: gen.CoverArt{Enabled: st.CoverArt}, RewindCards: rewindCardsOut(st.RewindCards),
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
	return gen.GuestAccess{Timeframes: kindsOut[gen.GuestTimeframeKind](ga.Timeframes), Heatmap: ga.Heatmap, ShowMore: ga.ShowMore, Rewind: rewindOut(ga.Rewind)}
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
func kindsOut[T gen.TimeframeKind | gen.GuestTimeframeKind](ks []timeframe.Kind) []T {
	out := make([]T, len(ks))
	for i, k := range ks {
		out[i] = T(k)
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

func (s strictServer) SetRewindCards(ctx context.Context, req gen.SetRewindCardsRequestObject) (gen.SetRewindCardsResponseObject, error) {
	if s.settings == nil {
		return nil, errs.ErrUnavailable
	}
	if req.Body == nil { // the validator requires the body; never reached
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "required"}}}
	}
	var off []string
	if req.Body.Off != nil {
		off = make([]string, len(req.Body.Off))
		for i, c := range req.Body.Off {
			off[i] = string(c)
		}
	}
	cards, err := s.settings.SetRewindCards(ctx, off)
	if err != nil {
		return nil, err
	}
	return gen.SetRewindCards200JSONResponse(rewindCardsOut(cards)), nil
}

func rewindCardsOut(cards []settings.RewindCard) gen.RewindCards {
	out := make(gen.RewindCards, len(cards))
	for i, c := range cards {
		periods := make([]gen.RewindCardPeriod, len(c.Periods))
		for j, p := range c.Periods {
			periods[j] = gen.RewindCardPeriod{Kind: gen.RewindKind(p.Kind), Guests: guestsGet(p.Gate)}
			if p.By != "" {
				periods[j].By = new(gen.RewindCardPeriodBy(p.By))
			}
		}
		out[i] = gen.RewindCardSetting{Card: gen.RewindCard(c.Card), On: c.On, Periods: periods}
	}
	return out
}

// guestsGet is a card's gate as the API writes it: the reason, else the missing part, else "shown".
func guestsGet(g rewind.Gate) gen.RewindCardPeriodGuests {
	return gen.RewindCardPeriodGuests(cmp.Or(string(g.Closed), string(g.Missing), "shown"))
}
