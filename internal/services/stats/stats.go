// Package stats answers the statistics of the current account for a timeframe (ADR-0013, ADR-0014): top artists,
// tracks and releases, the heatmap, totals and streaks. Every operation authorizes the timeframe for the caller's
// role (services/period) before it reads a statistic.
package stats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
	"github.com/tilnp/cassetta/internal/services/period"
)

// Store is what the statistics read.
type Store interface {
	persistence.GenerationReader
	persistence.AccountStore
	persistence.SettingsStore
	persistence.StatsReader
}

// Authorizer decides whether the caller may see a timeframe, and how much of a top list (services/period).
type Authorizer interface {
	Authorize(ctx context.Context, spec timeframe.Spec) error
	AuthorizeHeatmap(ctx context.Context) error
	TopListLimit(ctx context.Context) (int, error)
}

// Options configure the service; zero values take the defaults.
type Options struct {
	Now       func() time.Time
	CacheSize int // results kept; 0 is DefaultCacheSize
	// Stopping is done once the server is told to stop: a request's statistic that isn't answered yet, waiting for a
	// connection or running, is then refused (errs.ErrUnavailable). nil: never.
	Stopping context.Context
}

// AnswerLimit is how long a request's statistic may take, the wait for a connection included: the server has 60 s to answer
// and must still be able to send the refusal.
const AnswerLimit = 55 * time.Second

// Service answers statistics.
type Service struct {
	store    Store
	period   Authorizer
	now      func() time.Time
	stopping context.Context // see Options
	cache    *cache
	reads    sharedReads
}

// NewService returns the stats service.
func NewService(store Store, period Authorizer, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.CacheSize <= 0 {
		opts.CacheSize = DefaultCacheSize
	}
	return &Service{store: store, period: period, now: opts.Now, stopping: opts.Stopping, cache: newCache(opts.CacheSize, DefaultCacheBytes)}
}

// Close waits until no read of the service uses the database any more and refuses new ones (errs.ErrUnavailable). A read whose
// last caller has left runs on until SQLite sees that it was ended. Call it once nobody waits for a statistic: Stopping is
// done and the jobs that warm the totals have been closed.
func (s *Service) Close() { s.reads.close() }

// answer runs a request's read of the statistics under a context that ends when the read may go on no longer: after
// AnswerLimit or once the server is told to stop (errs.ErrUnavailable both), or when the client hangs up. A query that is
// ended while it runs fails with an error of SQLite's own, so once the context has ended its error counts.
func answer[T any](ctx context.Context, s *Service, read func(context.Context) (T, error)) (T, error) {
	var out T
	err := boundwait.Do(ctx, s.stopping, AnswerLimit, func(ctx context.Context) (err error) {
		if out, err = read(ctx); err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	})
	if err != nil {
		var none T
		return none, err
	}
	return out, nil
}

// Query names a timeframe (timeframe.Parse's parameters) and, for a chart, a page.
type Query struct {
	Timeframe        timeframe.Kind
	Anchor, From, To string
	Limit, Offset    int // charts only; Limit 0 is DefaultLimit
}

// Chart limits (the API's).
const (
	DefaultLimit = 50
	MaxLimit     = period.MaxTopListLimit
)

// Entry is a chart entry (the API reads services, never persistence, ADR-0002).
type Entry = persistence.ChartEntry

// Chart is a page of a top list for a resolved timeframe.
type Chart struct {
	Range timeframe.Range
	persistence.Chart
}

// scope is a query resolved for reading: the range, the account (found is false before setup: no listens) and
// today in the configured zone.
type scope struct {
	rng   timeframe.Range
	read  persistence.StatsRange
	found bool
	today int64
}

// resolve checks the query's timeframe (a 400), authorizes it for the caller (a 403 for a guest's hidden kind or
// custom range that isn't whole months) and only then reads: the zone, the clock's today in it, and the current
// account. Any extra checks (the heatmap's) run after the timeframe's, still before the reads.
func (s *Service) resolve(ctx context.Context, q Query, checks ...func(context.Context) error) (scope, error) {
	spec, err := timeframe.Parse(q.Timeframe, q.Anchor, q.From, q.To)
	if err != nil {
		return scope{}, err
	}
	if err := s.period.Authorize(ctx, spec); err != nil {
		return scope{}, err
	}
	for _, check := range checks {
		if err := check(ctx); err != nil {
			return scope{}, err
		}
	}
	loc, err := s.zone(ctx)
	if err != nil {
		return scope{}, err
	}
	now := s.now()
	sc := scope{rng: spec.Range(now, loc), today: timeframe.Today(now, loc)}
	sc.read = persistence.StatsRange{Start: sc.rng.Start, End: sc.rng.End}
	acct, err := s.store.CurrentAccount(ctx)
	switch {
	case errors.Is(err, errs.ErrNotFound): // before setup: no listens, every statistic is empty
	case err != nil:
		return scope{}, fmt.Errorf("stats: the current account: %w", err)
	default:
		sc.read.AccountID, sc.found = acct.ID, true
	}
	return sc, nil
}

// zone is the configured zone of local_ts (ADR-0014); unset, malformed or unknown is a 500.
func (s *Service) zone(ctx context.Context) (*time.Location, error) {
	return period.Zone(ctx, s.store)
}

// page checks a chart's page (the API validates it first; the service again).
func page(q Query) (persistence.Page, error) {
	p := persistence.Page{Limit: q.Limit, Offset: q.Offset}
	if p.Limit == 0 {
		p.Limit = DefaultLimit
	}
	var bad []errs.FieldError
	switch {
	case p.Limit < 1:
		bad = append(bad, errs.FieldError{Path: "limit", Rule: "minimum"})
	case p.Limit > MaxLimit:
		bad = append(bad, errs.FieldError{Path: "limit", Rule: "maximum"})
	}
	if p.Offset < 0 {
		bad = append(bad, errs.FieldError{Path: "offset", Rule: "minimum"})
	}
	if bad != nil {
		return persistence.Page{}, &errs.ValidationError{Fields: bad}
	}
	return p, nil
}

// key is the cache key of op for the scope (and a chart's page). The last 24 hours end now, so their range is new
// every second: they are never kept, as an entry would only push out ones that are read again (ADR-0013).
func (sc scope) key(op string, p persistence.Page) cacheKey {
	return cacheKey{
		op: op, account: sc.read.AccountID, start: sc.read.Start, end: sc.read.End, limit: p.Limit, off: p.Offset,
		uncached: sc.rng.Kind == timeframe.Last24Hours,
	}
}

// chart answers a top list through read, cached as op. The page is clipped to the caller's top-list cap first
// (services/period.TopListLimit: a guest's 10 or 25, ADR-0012 amendment 2026-12-14; the admin's none): no entry past
// the cap's position is read for it, and its total is at most the cap.
func (s *Service) chart(ctx context.Context, op string, q Query, read readChart) (Chart, error) {
	return answer(ctx, s, func(ctx context.Context) (Chart, error) { return s.readChart(ctx, op, q, read) })
}

// readChart reads a page of a top list from the store.
type readChart func(context.Context, persistence.StatsRange, persistence.Page) (persistence.Chart, error)

func (s *Service) readChart(ctx context.Context, op string, q Query, read readChart) (Chart, error) {
	asked, err := page(q)
	if err != nil {
		return Chart{}, err
	}
	var p clipped
	sc, err := s.resolve(ctx, q, func(ctx context.Context) error {
		limit, err := s.period.TopListLimit(ctx)
		if err != nil {
			return err
		}
		p = capped(asked, limit)
		return nil
	})
	if err != nil {
		return Chart{}, err
	}
	out := Chart{Range: sc.rng, Chart: persistence.Chart{Entries: []persistence.ChartEntry{}}}
	if !sc.found {
		return out, nil
	}
	c, err := cached(ctx, s, sc.key(op, p.Page), func(ctx context.Context) (persistence.Chart, error) { return read(ctx, sc.read, p.Page) })
	if err != nil {
		return Chart{}, err
	}
	out.Chart = c
	if p.none {
		out.Entries = []persistence.ChartEntry{}
	}
	out.Total = min(out.Total, int64(p.cap))
	return out, nil
}

// clipped is a chart's page within a top-list cap: none when it starts at or past the cap (read as the first entry
// only, for the total).
type clipped struct {
	persistence.Page
	cap  int
	none bool
}

// capped clips p to the first limit entries.
func capped(p persistence.Page, limit int) clipped {
	if p.Offset >= limit {
		return clipped{Page: persistence.Page{Limit: 1}, cap: limit, none: true}
	}
	p.Limit = min(p.Limit, limit-p.Offset)
	return clipped{Page: p, cap: limit}
}

// TopArtists ranks the timeframe's artists by plays; a play counts for every credited artist (ADR-0008). Hidden
// artists are left out; their listens still count for their co-artists (ADR-0012).
func (s *Service) TopArtists(ctx context.Context, q Query) (Chart, error) {
	return s.chart(ctx, "top-artists", q, s.store.TopArtists)
}

// TopTracks ranks the timeframe's tracks by plays: a song's versions across releases are one track (ADR-0009). A
// hidden track, or one of a hidden primary artist, is left out (ADR-0012). Each entry carries its most-played credit
// in the timeframe; a guest's leaves hidden artists out, and a guest's titles their feat. parts, so neither names a
// hidden artist (ADR-0012 amendment).
func (s *Service) TopTracks(ctx context.Context, q Query) (Chart, error) {
	c, err := s.chart(ctx, "top-tracks", q, s.store.TopTracks)
	if err != nil || access.RoleOf(ctx) == access.Admin {
		return c, err
	}
	return forGuests(c, UntitledTrack), nil
}

// The names a guest sees for a title that is nothing but feat. parts (open question 31, ADR-0012 amendment): the
// title as stored would name the featured artist, and a title is never blank. The admin sees the title as stored.
const (
	UntitledTrack   = "Untitled track"
	UntitledRelease = "Untitled release"
)

// forGuests is a track or release chart as a guest sees it: titles without feat. parts (untitled when nothing is
// left), credits without hidden artists. A copy, so the cached chart, which serves the admin too, stays as read.
func forGuests(c Chart, untitled string) Chart {
	entries := make([]Entry, len(c.Entries))
	for i, e := range c.Entries {
		e.Name, e.Credit = keys.WithoutFeats(e.Name), shownArtists(e.Credit)
		if e.Name == "" {
			e.Name = untitled
		}
		entries[i] = e
	}
	c.Entries = entries
	return c
}

// shownArtists is a new list of the credited artists a guest may see: none that is hidden or excluded.
func shownArtists(in []persistence.CreditedArtist) []persistence.CreditedArtist {
	out := make([]persistence.CreditedArtist, 0, len(in))
	for _, a := range in {
		if !a.Hidden {
			out = append(out, a)
		}
	}
	return out
}

// TopReleases ranks the timeframe's releases by plays; listens without a release don't count. A hidden release, or
// one of a hidden album artist, is left out (ADR-0012). A guest's titles leave out their feat. parts, a credit
// string that could name a hidden artist (ADR-0012 amendment).
func (s *Service) TopReleases(ctx context.Context, q Query) (Chart, error) {
	c, err := s.chart(ctx, "top-releases", q, s.store.TopReleases)
	if err != nil || access.RoleOf(ctx) == access.Admin {
		return c, err
	}
	return forGuests(c, UntitledRelease), nil
}

// Heatmap is a resolved timeframe's local days with plays.
type Heatmap struct {
	Range timeframe.Range
	Days  []persistence.DayCount
}

// Heatmap counts the timeframe's plays and listening time per local day (ADR-0014: a DST day is one day). Hidden
// entities' listens count, excluded ones don't (ADR-0012). A guest sees it only when the admin allows it
// (guest_heatmap, ADR-0014 amendment 2026-12-13).
func (s *Service) Heatmap(ctx context.Context, q Query) (Heatmap, error) {
	return answer(ctx, s, func(ctx context.Context) (Heatmap, error) { return s.readHeatmap(ctx, q) })
}

func (s *Service) readHeatmap(ctx context.Context, q Query) (Heatmap, error) {
	sc, err := s.resolve(ctx, q, s.period.AuthorizeHeatmap)
	if err != nil {
		return Heatmap{}, err
	}
	out := Heatmap{Range: sc.rng, Days: []persistence.DayCount{}}
	if !sc.found {
		return out, nil
	}
	if out.Days, err = s.heatmap(ctx, sc); err != nil {
		return Heatmap{}, err
	}
	return out, nil
}

// Totals are a resolved timeframe's plays, listening time and distinct artists, releases and tracks, as the caller
// may see them.
type Totals struct {
	Range      timeframe.Range
	Plays      int64
	DurationMS int64
	persistence.Distinct
}

// Totals sums the timeframe's plays and listening time (hidden entities' listens included, excluded ones not) and
// counts its distinct artists, releases and tracks: the admin's counts include hidden entities, a guest's leave out
// what the charts leave out, so a count never reveals a hidden entity (ADR-0012).
func (s *Service) Totals(ctx context.Context, q Query) (Totals, error) {
	return answer(ctx, s, func(ctx context.Context) (Totals, error) { return s.readTotals(ctx, q) })
}

func (s *Service) readTotals(ctx context.Context, q Query) (Totals, error) {
	sc, err := s.resolve(ctx, q)
	if err != nil {
		return Totals{}, err
	}
	out := Totals{Range: sc.rng}
	if !sc.found {
		return out, nil
	}
	t, err := cached(ctx, s, sc.key("totals", persistence.Page{}), func(ctx context.Context) (persistence.Totals, error) {
		return s.store.Totals(ctx, sc.read)
	})
	if err != nil {
		return Totals{}, err
	}
	out.Plays, out.DurationMS, out.Distinct = t.Plays, t.DurationMS, t.Shown
	if access.RoleOf(ctx) == access.Admin {
		out.Distinct = t.All
	}
	return out, nil
}

// heatmap is the scope's days with plays, cached; the heatmap and the streaks share it.
func (s *Service) heatmap(ctx context.Context, sc scope) ([]persistence.DayCount, error) {
	return cached(ctx, s, sc.key("heatmap", persistence.Page{}), func(ctx context.Context) ([]persistence.DayCount, error) {
		return s.store.Heatmap(ctx, sc.read)
	})
}

// WarmTotals reads the current account's all-time totals into the cache (ADR-0013 amendment): the import and sync
// services call it when a job that changed listens ends, so the dashboard's first read is a hit. It is no caller's
// request, so no role applies; one entry serves the admin and guests. Before setup it does nothing.
func (s *Service) WarmTotals(ctx context.Context) error {
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stats: the current account: %w", err)
	}
	spec, err := timeframe.Parse(timeframe.AllTime, "", "", "")
	if err != nil {
		return err
	}
	rng := spec.Range(s.now(), time.UTC) // all time doesn't depend on the clock or the zone
	sc := scope{rng: rng, found: true, read: persistence.StatsRange{AccountID: acct.ID, Start: rng.Start, End: rng.End}}
	_, err = cached(ctx, s, sc.key("totals", persistence.Page{}), func(ctx context.Context) (persistence.Totals, error) {
		return s.store.Totals(ctx, sc.read)
	})
	return err
}
