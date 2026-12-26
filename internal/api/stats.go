package api

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// Stats answers statistics for a timeframe (ADR-0013); services/stats implements it, authorizing the timeframe for
// the caller's role.
type Stats interface {
	TopArtists(ctx context.Context, q stats.Query) (stats.Chart, error)
	TopTracks(ctx context.Context, q stats.Query) (stats.Chart, error)
	TopReleases(ctx context.Context, q stats.Query) (stats.Chart, error)
	Heatmap(ctx context.Context, q stats.Query) (stats.Heatmap, error)
	Totals(ctx context.Context, q stats.Query) (stats.Totals, error)
	Streaks(ctx context.Context, q stats.Query) (stats.Streaks, error)
}

// query is a stats query from the shared timeframe parameters; limit and offset are nil for all but the charts.
func query(kind gen.Timeframe, anchor, from, to *string, limit, offset *int) stats.Query {
	q := stats.Query{Timeframe: timeframe.Kind(kind), Anchor: deref(anchor), From: deref(from), To: deref(to)}
	if limit != nil {
		q.Limit = *limit
	}
	if offset != nil {
		q.Offset = *offset
	}
	return q
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s strictServer) GetTopArtists(ctx context.Context, req gen.GetTopArtistsRequestObject) (gen.GetTopArtistsResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	c, err := s.stats.TopArtists(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, p.Limit, p.Offset))
	if err != nil {
		return nil, err
	}
	covers, err := s.addresses(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetTopArtists200JSONResponse{
		Timeframe: resolved(c.Range), Total: c.Total, Artists: make([]gen.ArtistEntry, len(c.Entries)),
	}
	for i, e := range c.Entries {
		out.Artists[i] = artistEntry(e, covers)
	}
	return out, nil
}

func (s strictServer) GetTopTracks(ctx context.Context, req gen.GetTopTracksRequestObject) (gen.GetTopTracksResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	c, err := s.stats.TopTracks(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, p.Limit, p.Offset))
	if err != nil {
		return nil, err
	}
	covers, err := s.addresses(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetTopTracks200JSONResponse{
		Timeframe: resolved(c.Range), Total: c.Total, Tracks: make([]gen.TrackEntry, len(c.Entries)),
	}
	for i, e := range c.Entries {
		out.Tracks[i] = trackEntry(e, covers)
	}
	return out, nil
}

func (s strictServer) GetTopReleases(ctx context.Context, req gen.GetTopReleasesRequestObject) (gen.GetTopReleasesResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	c, err := s.stats.TopReleases(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, p.Limit, p.Offset))
	if err != nil {
		return nil, err
	}
	covers, err := s.addresses(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.GetTopReleases200JSONResponse{
		Timeframe: resolved(c.Range), Total: c.Total, Releases: make([]gen.ReleaseEntry, len(c.Entries)),
	}
	for i, e := range c.Entries {
		out.Releases[i] = releaseEntry(e, covers)
	}
	return out, nil
}

func (s strictServer) GetHeatmap(ctx context.Context, req gen.GetHeatmapRequestObject) (gen.GetHeatmapResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	h, err := s.stats.Heatmap(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, nil, nil))
	if err != nil {
		return nil, err
	}
	out := gen.GetHeatmap200JSONResponse{Timeframe: resolved(h.Range)}
	out.Days = make([]struct {
		Date       openapi_types.Date `json:"date"`
		DurationMs int64              `json:"durationMs"`
		Plays      int64              `json:"plays"`
	}, len(h.Days))
	for i, d := range h.Days {
		out.Days[i].Date, out.Days[i].Plays, out.Days[i].DurationMs = date(d.Day), d.Plays, d.DurationMS
	}
	return out, nil
}

func (s strictServer) GetTotals(ctx context.Context, req gen.GetTotalsRequestObject) (gen.GetTotalsResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	t, err := s.stats.Totals(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, nil, nil))
	if err != nil {
		return nil, err
	}
	return gen.GetTotals200JSONResponse{
		Timeframe: resolved(t.Range), Plays: t.Plays, DurationMs: t.DurationMS,
		Artists: t.Artists, Releases: t.Releases, Tracks: t.Tracks,
	}, nil
}

func (s strictServer) GetStreaks(ctx context.Context, req gen.GetStreaksRequestObject) (gen.GetStreaksResponseObject, error) {
	if s.stats == nil {
		return nil, errs.ErrUnavailable
	}
	p := req.Params
	st, err := s.stats.Streaks(ctx, query(p.Timeframe, p.Anchor, p.From, p.To, nil, nil))
	if err != nil {
		return nil, err
	}
	out := gen.GetStreaks200JSONResponse{
		Timeframe: resolved(st.Range), Longest: streak(st.Longest, st.Dated),
		ActiveDays: st.ActiveDays, AverageDailyPlays: st.AverageDailyPlays,
	}
	if st.Current != nil {
		c := streak(*st.Current, st.Dated)
		out.Current = &c
	}
	return out, nil
}

func artistEntry(e stats.Entry, covers art.Addresses) gen.ArtistEntry {
	return counts(e, covers.Of(art.KindArtist, e.ID, e.CoverMBID))
}

func trackEntry(e stats.Entry, covers art.Addresses) gen.TrackEntry {
	n := counts(e, covers.Of(art.KindTrack, e.ID, e.CoverMBID))
	out := gen.TrackEntry{
		Rank: n.Rank, Id: n.Id, Name: n.Name, Plays: n.Plays, DurationMs: n.DurationMs, Cover: n.Cover,
		Artist: gen.EntityRef{Id: e.ArtistID, Name: e.ArtistName}, Credit: make([]gen.EntityRef, len(e.Credit)),
	}
	for i, a := range e.Credit { // the service already left out what a guest may not see
		out.Credit[i] = gen.EntityRef{Id: a.ID, Name: a.Name}
	}
	return out
}

func releaseEntry(e stats.Entry, covers art.Addresses) gen.ReleaseEntry {
	n := counts(e, covers.Of(art.KindRelease, e.ID, e.CoverMBID))
	return gen.ReleaseEntry{
		Rank: n.Rank, Id: n.Id, Name: n.Name, Plays: n.Plays, DurationMs: n.DurationMs, Cover: n.Cover,
		Artist: gen.EntityRef{Id: e.ArtistID, Name: e.ArtistName}, Compilation: e.Compilation,
	}
}

// counts is a chart entry's shared fields. The cover's MBID itself is never sent (ADR-0012).
func counts(e stats.Entry, cover *art.Address) gen.ChartCounts {
	out := gen.ChartCounts{Rank: e.Rank, Id: e.ID, Name: e.Name, Plays: e.Plays, DurationMs: e.DurationMS}
	if cover != nil {
		out.Cover = &gen.Cover{Small: cover.Small, Large: cover.Large}
	}
	return out
}

// addresses are for this answer's covers; without the service, none.
func (s strictServer) addresses(ctx context.Context) (art.Addresses, error) {
	if s.art == nil {
		return art.Addresses{}, nil
	}
	return s.art.Addresses(ctx)
}

// resolved is a timeframe as the API echoes it; all time has no days.
func resolved(r timeframe.Range) gen.ResolvedTimeframe {
	out := gen.ResolvedTimeframe{Kind: gen.TimeframeKind(r.Kind)}
	if !r.All {
		first, last := date(r.First), date(r.Last)
		out.First, out.Last = &first, &last
	}
	return out
}

// streak is a streak as the API shows it: its days only when dated (ADR-0014 amendment 2026-12-13).
func streak(s stats.Streak, dated bool) gen.Streak {
	out := gen.Streak{Days: s.Days}
	if s.Days > 0 && dated {
		first, last := date(s.First), date(s.Last)
		out.First, out.Last = &first, &last
	}
	return out
}

// date is a local day (timeframe.DayOf) as an API date.
func date(day int64) openapi_types.Date {
	return openapi_types.Date{Time: timeframe.DayTime(day)}
}
