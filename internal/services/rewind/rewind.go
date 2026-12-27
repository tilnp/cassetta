// Package rewind answers a week, a month, a year or all time as cards (ADR-0033): what the caller may see of each is decided
// here and in services/period (ADR-0034), never by the client.
package rewind

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// Store is what Rewind reads.
type Store interface {
	persistence.AccountStore
	persistence.RewindStore
}

// Authorizer decides which periods the caller may open, and what else of them they may see (services/period).
type Authorizer interface {
	AuthorizeRewind(ctx context.Context, p rewind.Period) (rewind.Viewer, error)
	RewindViewer(ctx context.Context) (rewind.Viewer, error)
	Today(ctx context.Context) (int64, error)
	TopListLimit(ctx context.Context) (int, error)
}

// Service answers Rewind.
type Service struct {
	store   Store
	period  Authorizer
	results *stats.Results
	turn    chan struct{} // holds the one computation that runs (ADR-0033)
	// maxBytes bounds the memory of a computation, about: the catalog, the history and both scans together.
	maxBytes int
}

// NewService returns the service. results keeps what it computes, together with the statistics.
func NewService(store Store, period Authorizer, results *stats.Results) *Service {
	return &Service{store: store, period: period, results: results, turn: make(chan struct{}, 1), maxBytes: rewind.MaxBytes}
}

// Rewind is a period's cards as the caller may see them. A card without enough data is nil.
type Rewind struct {
	Period      rewind.Period
	Until       *int64 // of a year's preview, the day it runs to; else nil
	Main        Main
	TopArtists  *TopArtists
	TopReleases []Entry
	TopTracks   []Entry
	CoverWall   []Entry // albums with a cover, the most played first; without numbers in the API
	Discoveries *Discoveries
	Comebacks   []Comeback
	Breakdown   *Breakdown
	Diversity   *Diversity
	Clock       *Clock
	Weekdays    *Weekdays
	TopDays     *TopDays
	OnRepeat    *OnRepeat
	DeepDives   []DeepDive
	Loyal       *Loyal
	Climbers    *Climbers
	Duo         *Duo
	Milestones  *Milestones
	Reached     Reached
	Session     *Session
	Binge       *Binge
	Bookends    *Bookends
}

// Entry is an artist, an album or a track with its plays, as in a top list.
type Entry = stats.Entry

// Period answers the cards of a period. A refusal is errs.ErrForbidden, the same for every reason (services/period).
func (s *Service) Period(ctx context.Context, p rewind.Period) (Rewind, error) {
	return stats.Answer(ctx, s.results, func(ctx context.Context) (Rewind, error) {
		v, err := s.period.AuthorizeRewind(ctx, p)
		if err != nil {
			return Rewind{}, err
		}
		limit, err := s.period.TopListLimit(ctx)
		if err != nil {
			return Rewind{}, err
		}
		d, err := s.data(ctx, p, v.Today)
		if err != nil {
			return Rewind{}, err
		}
		return view{Viewer: v, period: p, data: d, limit: limit}.rewind(), nil
	})
}

// view is a period's data and who looks at it: each card is a method that leaves out what they may not see.
type view struct {
	rewind.Viewer
	*data
	period rewind.Period
	limit  int // how many entries of a top list they may see (ADR-0012)
}

func (v view) rewind() Rewind {
	var until *int64
	if v.period.Preview(v.Today) {
		until = new(v.Today)
	}
	return Rewind{
		Period: v.period, Until: until, Main: v.main(),
		TopArtists:  card(v, rewind.CardTopArtists, v.topArtists),
		TopReleases: card(v, rewind.CardTopReleases, v.topReleases),
		TopTracks:   card(v, rewind.CardTopTracks, v.topTracks),
		CoverWall:   card(v, rewind.CardCoverWall, v.coverWall),
		Discoveries: card(v, rewind.CardDiscoveries, v.discoveries),
		Comebacks:   card(v, rewind.CardComebacks, v.comebacks),
		Breakdown:   card(v, rewind.CardBreakdown, v.breakdown),
		Diversity:   card(v, rewind.CardDiversity, v.diversity),
		Clock:       card(v, rewind.CardClock, v.clock),
		Weekdays:    card(v, rewind.CardWeekdays, v.weekdays),
		TopDays:     card(v, rewind.CardTopDays, v.topDays),
		OnRepeat:    card(v, rewind.CardOnRepeat, v.onRepeat),
		DeepDives:   card(v, rewind.CardDeepDives, v.deepDives),
		Loyal:       card(v, rewind.CardLoyal, v.loyal),
		Climbers:    card(v, rewind.CardClimbers, v.climbers),
		Duo:         card(v, rewind.CardDuo, v.duo),
		Milestones:  card(v, rewind.CardMilestones, v.milestones),
		Reached: Reached{
			Artists:  card(v, rewind.CardArtistMilestones, v.artistMilestones),
			Releases: card(v, rewind.CardReleaseMilestones, v.releaseMilestones),
			Tracks:   card(v, rewind.CardTrackMilestones, v.trackMilestones),
		},
		Session:  card(v, rewind.CardSession, v.session),
		Binge:    card(v, rewind.CardBinge, v.binge),
		Bookends: card(v, rewind.CardBookends, v.bookends),
	}
}

// card is what of makes, or nothing where the period doesn't have the card (rewind.Cards). Every card goes through it.
func card[T any](v view, c rewind.Card, of func() T) (out T) {
	if !c.On(v.period.Kind) {
		return out
	}
	return of()
}

// span is the days a period is computed for, and those it is compared with.
type span struct {
	kind        timeframe.Kind
	first, last int64
	over        bool // whether last is over, not today as in a preview and in all time
	prev        *days
}

type days struct{ first, last int64 }

func (d days) of(account int64) persistence.StatsRange {
	return persistence.StatsRange{AccountID: account, Start: d.first * timeframe.SecondsPerDay, End: (d.last + 1) * timeframe.SecondsPerDay}
}

// key names the span's data. A year's preview is of the day: its last day is today, and so it is computed again the next day, also
// without new listens. The days it is compared with belong to the key too, and so does whether it is over: on 31 December the
// year has the same days as later on.
func (s span) key(account int64) stats.Key {
	op := "rewind-" + string(s.kind)
	if s.prev != nil {
		op = fmt.Sprintf("%s-%d-%d", op, s.prev.first, s.prev.last)
	}
	if s.over {
		op += "-over"
	}
	return stats.Key{Op: op, Account: account, Start: s.first, End: s.last}
}

// heard reports whether anything was heard on the span's days or on those it is compared with; on is the days with listens, in order.
func (s span) heard(on []int64) bool {
	one := func(d days) bool {
		i, _ := slices.BinarySearch(on, d.first)
		return i < len(on) && on[i] <= d.last
	}
	return one(days{s.first, s.last}) || s.prev != nil && one(*s.prev)
}

// data is what a period's cards are made of, the same for everyone who may open it: it names no hidden entity, except where a
// field says so, and nobody modifies it.
type data struct {
	span  span // of the facts
	facts *rewind.Facts
	prev  *rewind.Facts     // of the days it is compared with; nil when nothing was heard on them
	whole bool              // whether the listens reach back to the first of those days
	was   []rewind.Standing // how the top artists stood on them
	out   []Move            // the top artists of those days that aren't any more

	artists, releases, tracks []Entry
	wall                      []Entry // the most played albums with a cover
	since                     int64   // the day the first of artists was first heard, ever

	news *rewind.NewDay // what was first heard in the period; nil when it isn't said (discoveries)

	gaps []rewind.Gap // the comebacks

	favourites []rewind.Standing // the first of the artists in the top of every part of the period,
	loyalists  int               // how many of them there are, and
	parts      int               // how many parts that were

	playMarks   []rewind.PlayMark
	minuteMarks []rewind.MinuteMark
	marks       map[persistence.Kind][]rewind.Mark // each entity's highest milestone in the period, the highest first

	// The listens that the admin sees as they were, each with its own credit; hidden ones too, so never for a guest.
	listens map[heard]Entry

	about map[persistence.Kind]map[int64]Entry // the entities that a card names by their id
}

// How many entries of each top list a period's cards need.
const (
	artistsRead  = 10
	releasesRead = 500 // the cover wall looks for covers this far down; only what the cards show is kept
	tracksRead   = topEntries
)

// Size is about how much memory it takes (stats.Sized).
func (d *data) Size() int {
	n := d.facts.Size()
	if d.prev != nil {
		n += d.prev.Size()
	}
	for _, m := range d.out {
		n += stats.SizeOfEntries([]Entry{m.Artist})
	}
	return n + stats.SizeOfEntries(d.artists) + stats.SizeOfEntries(d.releases) + stats.SizeOfEntries(d.wall) + stats.SizeOfEntries(d.tracks) + d.sizeOfAbout()
}

func (d *data) sizeOfAbout() (n int) {
	for _, e := range d.listens {
		n += stats.SizeOfEntries([]Entry{e})
	}
	for _, entities := range d.about {
		for _, e := range entities {
			n += stats.SizeOfEntries([]Entry{e})
		}
	}
	return n
}

// history is the listens' history, and the generation of the data it was read from.
type history struct {
	*rewind.History
	gen int64
}

// errMoved ends a read whose snapshot is newer than the history it was given.
var errMoved = errors.New("rewind: the data changed meanwhile")

// data reads the period's data, or what is kept of it. Without an account or listens it is empty.
func (s *Service) data(ctx context.Context, p rewind.Period, today int64) (*data, error) {
	none := &data{facts: &rewind.Facts{}}
	var sp span
	var begun bool
	if sp.first, sp.last, begun = p.Span(today); !begun {
		return none, nil
	}
	sp.kind, sp.over = p.Kind, sp.last < today
	if first, last, ok := p.PreviousSpan(today); ok {
		sp.prev = &days{first, last}
	}
	acct, err := s.store.CurrentAccount(ctx)
	if errors.Is(err, errs.ErrNotFound) { // before setup
		return none, nil
	}
	if err != nil {
		return nil, fmt.Errorf("rewind: the current account: %w", err)
	}
	h, err := s.history(ctx, acct.ID)
	if err != nil {
		return nil, err
	}
	if !sp.heard(h.Days) {
		return none, nil // many addresses are of such days: they take neither a turn nor room in the cache
	}
	return stats.Cached(ctx, s.results, sp.key(acct.ID), func(ctx context.Context) (*data, error) {
		for range 3 {
			h, err := s.history(ctx, acct.ID)
			if err != nil {
				return nil, err
			}
			if d, err := s.read(ctx, acct.ID, sp, h); !errors.Is(err, errMoved) {
				return d, err
			}
		}
		return s.read(ctx, acct.ID, sp, nil) // something keeps writing: read both from one snapshot
	})
}

// snapshot runs fn in a snapshot of the store, one at a time: each can take maxBytes. Who waits for their turn has no snapshot
// open yet, and leaves when ctx ends.
func (s *Service) snapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
		return s.store.RewindSnapshot(ctx, fn)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// history is the account's history, shared by every period.
func (s *Service) history(ctx context.Context, account int64) (*history, error) {
	return stats.Cached(ctx, s.results, stats.Key{Op: "rewind-history", Account: account}, func(ctx context.Context) (h *history, err error) {
		err = s.snapshot(ctx, func(tx persistence.RewindTx) error {
			cat, err := tx.Catalog(ctx, s.maxBytes)
			if err != nil {
				return err
			}
			h, err = s.readHistory(ctx, tx, cat, account)
			return err
		})
		return h, err
	})
}

func (s *Service) readHistory(ctx context.Context, tx persistence.RewindTx, cat rewind.Catalog, account int64) (*history, error) {
	gen, err := tx.DBGeneration(ctx)
	if err != nil {
		return nil, err
	}
	scan := rewind.NewHistoryScan(cat)
	everything := persistence.StatsRange{AccountID: account, Start: math.MinInt64, End: math.MaxInt64}
	if err := tx.EachPlay(ctx, everything, into(scan, s.maxBytes-cat.Bytes)); err != nil {
		return nil, err
	}
	return &history{History: scan.Result(), gen: gen}, nil
}

// into adds each listen to a scan, until that takes more than maxBytes of memory.
func into(scan interface {
	Add(p rewind.Play)
	Size() int
}, maxBytes int,
) func(rewind.Play) error {
	return func(p rewind.Play) error {
		if scan.Add(p); scan.Size() > maxBytes {
			return rewind.ErrTooLarge
		}
		return nil
	}
}

// read reads a span's data from one snapshot, whose generation must be h's (errMoved); without h it reads the history there too.
func (s *Service) read(ctx context.Context, account int64, sp span, h *history) (d *data, err error) {
	err = s.snapshot(ctx, func(tx persistence.RewindTx) error {
		cat, err := tx.Catalog(ctx, s.maxBytes)
		if err != nil {
			return err
		}
		if h == nil {
			if h, err = s.readHistory(ctx, tx, cat, account); err != nil {
				return err
			}
		} else if gen, err := tx.DBGeneration(ctx); err != nil {
			return err
		} else if gen != h.gen {
			return errMoved
		}
		d, err = s.compute(ctx, tx, cat, account, sp, h.History)
		return err
	})
	return d, err
}

// compute makes a span's data from a snapshot and the history of the same generation.
func (s *Service) compute(ctx context.Context, tx persistence.RewindTx, cat rewind.Catalog, account int64, sp span, h *rewind.History) (*data, error) {
	spare := s.maxBytes - cat.Bytes - h.Size() // memory; what the first scan takes is needed to the end
	scan := func(kind timeframe.Kind, d days) (*rewind.PeriodScan, error) {
		scan := rewind.NewPeriodScan(cat, kind)
		err := tx.EachPlay(ctx, d.of(account), into(scan, spare))
		spare -= scan.Size()
		return scan, err
	}
	now, err := scan(sp.kind, days{sp.first, sp.last})
	if err != nil {
		return nil, err
	}
	d := &data{span: sp}
	for _, list := range []struct {
		read    func(context.Context, persistence.StatsRange, persistence.Page) (persistence.Chart, error)
		limit   int
		entries *[]Entry
	}{{tx.TopArtists, artistsRead, &d.artists}, {tx.TopReleases, releasesRead, &d.releases}, {tx.TopTracks, tracksRead, &d.tracks}} {
		c, err := list.read(ctx, days{sp.first, sp.last}.of(account), persistence.Page{Limit: list.limit})
		if err != nil {
			return nil, err
		}
		*list.entries = c.Entries
	}
	d.releases, d.wall = slices.Clone(d.releases[:min(topEntries, len(d.releases))]), wallOf(d.releases)
	if len(d.artists) > 0 {
		i := slices.IndexFunc(h.Artists, func(f rewind.First) bool { return f.ID == d.artists[0].ID })
		d.since = timeframe.DayOf(h.Artists[i].At)
	}
	news := within(h.Artists, sp, func(f rewind.First) int64 { return f.At })
	top := make([]int64, len(d.artists))
	for i, a := range d.artists {
		top[i] = a.ID
	}
	if d.facts, err = now.Result(ctx, news, top); err != nil {
		return nil, err
	}
	d.news = newIn(sp, h)
	d.gaps = gapsIn(sp, h)
	d.playMarks = slices.Clone(within(h.PlayMarks, sp, func(m rewind.PlayMark) int64 { return m.At }))
	d.marks = map[persistence.Kind][]rewind.Mark{
		persistence.KindArtist: marksIn(sp, h.ArtistMarks), persistence.KindRelease: marksIn(sp, h.ReleaseMarks), persistence.KindTrack: marksIn(sp, h.TrackMarks),
	}
	d.minuteMarks = slices.Clone(within(h.MinuteMarks, sp, func(m rewind.MinuteMark) int64 { return m.At }))
	ids, parts := loyalOf(sp, d.facts.Buckets)
	loyal := now.Leading(ids, len(ids))
	d.favourites, d.loyalists, d.parts = slices.Clone(loyal[:min(maxLoyal, len(loyal))]), len(loyal), parts
	if sp.prev != nil {
		prev, err := scan("", *sp.prev)
		if err != nil {
			return nil, err
		}
		f, err := prev.Result(ctx, nil, nil)
		if err != nil {
			return nil, err
		}
		if f.Plays > 0 {
			d.prev, d.whole = f, timeframe.DayOf(h.First.At) <= sp.prev.first
			d.was = prev.Standings(top)
			if d.out, err = left(ctx, tx, sp.prev.of(account), now, top); err != nil {
				return nil, err
			}
		}
	}
	r := days{sp.first, sp.last}.of(account)
	if err := d.cut(ctx, tx, r); err != nil {
		return nil, err
	}
	if err := d.describe(ctx, tx, r); err != nil {
		return nil, err
	}
	if err := d.describeListens(ctx, tx, r, cat); err != nil {
		return nil, err
	}
	d.settle(sp.kind)
	return d, nil
}

// cut leaves of the lists that best made only as many as the cards show.
func (d *data) cut(ctx context.Context, tx persistence.RewindTx, r persistence.StatsRange) (err error) {
	if d.gaps, err = firstNamed(ctx, tx, r, persistence.KindArtist, d.gaps, comebacksOf(d.span.kind), compareGaps, func(g rewind.Gap) int64 { return g.Artist }); err != nil {
		return err
	}
	for kind, marks := range d.marks {
		if d.marks[kind], err = firstNamed(ctx, tx, r, kind, marks, maxMarks, compareMarks, func(m rewind.Mark) int64 { return m.ID }); err != nil {
			return err
		}
	}
	return nil
}

// namesAtOnce is how many equals' names firstNamed reads at a time: of very many, only those of the first ones stay in memory.
const namesAtOnce = 250

// firstNamed are the first n of the list in the order of compare, equals by name.
func firstNamed[T any](ctx context.Context, tx persistence.RewindTx, r persistence.StatsRange, kind persistence.Kind, list []T, n int,
	compare func(a, b T) int, id func(T) int64,
) ([]T, error) {
	if len(list) <= n {
		return list, nil
	}
	var first []T
	for some := range slices.Chunk(list, namesAtOnce) {
		some = slices.Concat(first, some)
		ids := make([]int64, len(some))
		for i, x := range some {
			ids[i] = id(x)
		}
		names, err := tx.Describe(ctx, kind, r, unique(ids))
		if err != nil {
			return nil, err
		}
		first = settled(some, n, compare, func(x T) string { return names[id(x)].Name })
	}
	return slices.Clone(first), nil
}

// describe reads what the cards say of the entities they name by id.
func (d *data) describe(ctx context.Context, tx persistence.RewindTx, r persistence.StatsRange) (err error) {
	var artists []int64
	for _, a := range d.facts.NewArtists {
		artists = append(artists, a.ID)
	}
	for _, g := range d.gaps {
		artists = append(artists, g.Artist)
	}
	if d.facts.Duo.Plays > 0 {
		artists = append(artists, d.facts.Duo.A, d.facts.Duo.B)
	}
	if d.facts.Binge.Plays > 0 {
		artists = append(artists, d.facts.Binge.Artist)
	}
	for _, a := range d.favourites {
		artists = append(artists, a.ID)
	}
	tracks := []int64{d.facts.Repeat.Track}
	if rewind.BreakdownBy(d.span.kind) == timeframe.Month { // the track of each month
		for _, b := range d.facts.Buckets {
			tracks = append(tracks, b.Track)
		}
	}
	tracks = slices.DeleteFunc(tracks, func(id int64) bool { return id == 0 })
	var releases []int64
	for _, r := range d.facts.DeepDives {
		releases = append(releases, r.Release)
	}
	d.about = map[persistence.Kind]map[int64]Entry{}
	for kind, ids := range map[persistence.Kind][]int64{persistence.KindArtist: artists, persistence.KindRelease: releases, persistence.KindTrack: tracks} {
		for _, m := range d.marks[kind] {
			ids = append(ids, m.ID)
		}
		if d.about[kind], err = tx.Describe(ctx, kind, r, unique(ids)); err != nil {
			return err
		}
	}
	return nil
}

// settle puts comebacks and milestones of the same second in the order of their names.
func (d *data) settle(kind timeframe.Kind) {
	name := func(id int64) string { return d.about[persistence.KindArtist][id].Name }
	for kind, marks := range d.marks {
		d.marks[kind] = settled(marks, maxMarks, compareMarks, func(m rewind.Mark) string { return d.about[kind][m.ID].Name })
	}
	d.gaps = settled(d.gaps, comebacksOf(kind), compareGaps, func(g rewind.Gap) string { return name(g.Artist) })
}

// best are the first n of a list in the order of compare, and every equal of the last of them.
func best[T any](list []T, n int, compare func(a, b T) int) []T {
	list = slices.Clone(list)
	slices.SortStableFunc(list, compare)
	for n < len(list) && n > 0 && compare(list[n-1], list[n]) == 0 {
		n++
	}
	return slices.Clone(list[:min(n, len(list))])
}

func settled[T any](list []T, n int, compare func(a, b T) int, name func(T) string) []T {
	slices.SortStableFunc(list, func(a, b T) int { return cmp.Or(compare(a, b), cmp.Compare(name(a), name(b))) })
	return list[:min(n, len(list))]
}

// artist is an artist a card names, with its plays there.
func (d *data) artist(a rewind.Ranked) Entry {
	e := d.about[persistence.KindArtist][a.ID]
	e.Plays = a.Plays
	return e
}

// track is a track a card names, with its plays there, as the viewer sees it; nil for none.
func (v view) track(id, plays int64) *Entry {
	if id == 0 {
		return nil
	}
	e := v.about[persistence.KindTrack][id]
	e.Plays = plays
	return &v.shown([]Entry{e}, stats.UntitledTrack, 1)[0]
}

// release is an album a card names, as the viewer sees it.
func (v view) release(id, plays int64) Entry {
	e := v.about[persistence.KindRelease][id]
	e.Plays = plays
	return v.shown([]Entry{e}, stats.UntitledRelease, 1)[0]
}

// within are the parts of a history that lie in the span; at is an element's time, by which they are in order.
func within[T any](all []T, sp span, at func(T) int64) []T {
	from, _ := slices.BinarySearchFunc(all, sp.first, func(x T, day int64) int { return cmp.Compare(timeframe.DayOf(at(x)), day) })
	to, _ := slices.BinarySearchFunc(all, sp.last+1, func(x T, day int64) int { return cmp.Compare(timeframe.DayOf(at(x)), day) })
	return all[from:to]
}
