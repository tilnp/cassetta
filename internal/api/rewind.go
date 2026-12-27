package api

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

// Rewind answers a period's cards (ADR-0033) and which periods there are; services/rewind implements it, authorizing the period for
// the caller's role and leaving out what they may not see.
type Rewind interface {
	Period(ctx context.Context, p domain.Period) (rewind.Rewind, error)
	Periods(ctx context.Context) ([]domain.Offer, error)
}

func (s strictServer) GetRewindPeriods(ctx context.Context, _ gen.GetRewindPeriodsRequestObject) (gen.GetRewindPeriodsResponseObject, error) {
	if s.rewind == nil {
		return nil, errs.ErrUnavailable
	}
	offers, err := s.rewind.Periods(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetRewindPeriods200JSONResponse{Kinds: each(offers, func(o domain.Offer) gen.RewindOffer {
		return gen.RewindOffer{Kind: gen.RewindKind(o.Kind), From: o.From.String(), To: o.To.String(), Preview: o.Preview, Heard: each(o.Heard, domain.Period.String), Upcoming: card(o.Upcoming, func(p domain.Period) gen.RewindUpcoming {
			return gen.RewindUpcoming{Address: p.String(), AvailableOn: date(p.AvailableFrom())}
		})}
	})}, nil
}

func (s strictServer) GetRewind(ctx context.Context, req gen.GetRewindRequestObject) (gen.GetRewindResponseObject, error) {
	if s.rewind == nil {
		return nil, errs.ErrUnavailable
	}
	p, err := domain.Parse(req.Period)
	if err != nil {
		return nil, err
	}
	r, err := s.rewind.Period(ctx, p)
	if err != nil {
		return nil, err
	}
	covers, err := s.addresses(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetRewind200JSONResponse(cardWriter{covers}.cards(r)), nil
}

// cardWriter writes cards as the API sends them, with the covers' addresses.
type cardWriter struct{ covers art.Addresses }

func (o cardWriter) cards(r rewind.Rewind) gen.Rewind {
	return gen.Rewind{
		Period: rewindPeriod(r), Main: rewindMain(r.Main),
		TopArtists:  card(r.TopArtists, o.topArtists),
		TopReleases: list(r.TopReleases, o.releaseEntry), TopTracks: list(r.TopTracks, o.trackEntry),
		CoverWall:         o.coverWall(r.CoverWall),
		Breakdown:         card(r.Breakdown, o.breakdown),
		Discoveries:       card(r.Discoveries, o.discoveries),
		Climbers:          card(r.Climbers, o.climbers),
		Clock:             card(r.Clock, func(c rewind.Clock) gen.RewindClock { return gen.RewindClock{Hours: c.Hours[:], Peak: c.Peak} }),
		Weekdays:          card(r.Weekdays, func(w rewind.Weekdays) gen.RewindWeekdays { return gen.RewindWeekdays{Days: w.Days[:], Peak: w.Peak} }),
		OnRepeat:          card(r.OnRepeat, o.onRepeat),
		Comebacks:         list(r.Comebacks, o.comeback),
		Milestones:        card(r.Milestones, o.milestones),
		TopDays:           card(r.TopDays, topDays),
		Duo:               card(r.Duo, o.duo),
		Diversity:         card(r.Diversity, diversity),
		ArtistMilestones:  list(r.Reached.Artists, o.artistMilestone),
		ReleaseMilestones: list(r.Reached.Releases, o.releaseMilestone),
		TrackMilestones:   list(r.Reached.Tracks, o.trackMilestone),
		DeepDives:         list(r.DeepDives, o.deepDive),
		Loyal:             card(r.Loyal, o.loyal),
		Binge:             card(r.Binge, o.binge),
		Session:           card(r.Session, session),
		Bookends:          card(r.Bookends, o.bookends),
	}
}

// card is a card as the API sends it; one that isn't there stays out.
func card[T, U any](c *T, write func(T) U) *U {
	if c == nil {
		return nil
	}
	out := write(*c)
	return &out
}

// list is a card that is only a list; without entries it stays out.
func list[T, U any](entries []T, write func(T) U) *[]U {
	if len(entries) == 0 {
		return nil
	}
	out := each(entries, write)
	return &out
}

func each[T, U any](entries []T, write func(T) U) []U {
	out := make([]U, len(entries))
	for i, e := range entries {
		out[i] = write(e)
	}
	return out
}

func rewindPeriod(r rewind.Rewind) gen.RewindPeriod {
	p := r.Period
	out := gen.RewindPeriod{Address: p.String(), Kind: gen.RewindKind(p.Kind), Preview: r.Until != nil, Until: card(r.Until, date)}
	if p.Kind != timeframe.AllTime {
		first, last := date(p.First), date(p.Last)
		out.First, out.Last = &first, &last
	}
	return out
}

func rewindMain(m rewind.Main) gen.RewindMain {
	return gen.RewindMain{
		Plays: m.Plays, DurationMs: m.DurationMS, DaysActive: m.DaysActive, Artists: m.Artists, Releases: m.Releases, Tracks: m.Tracks,
		Change: card(m.Change, func(c rewind.Change) gen.RewindChange {
			return gen.RewindChange{
				With: c.With.String(), SameDays: c.SameDays, Plays: c.Plays, DurationMs: c.DurationMS, DaysActive: c.DaysActive,
				Artists: c.Artists, Releases: c.Releases, Tracks: c.Tracks,
			}
		}),
	}
}

// known is a date as far as the viewer may know it.
func known(d domain.Date) *gen.RewindDate {
	if s := d.String(); s != "" {
		return &s
	}
	return nil
}

func (o cardWriter) cover(kind art.Kind, e rewind.Entry) *gen.Cover {
	return card(o.covers.Of(kind, e.ID, e.CoverMBID), func(a art.Address) gen.Cover { return gen.Cover{Small: a.Small, Large: a.Large} })
}

func (o cardWriter) artist(e rewind.Entry) gen.RewindArtist {
	return gen.RewindArtist{Id: e.ID, Name: e.Name, Cover: o.cover(art.KindArtist, e)}
}

func (o cardWriter) track(e rewind.Entry) gen.RewindTrack {
	t := o.trackEntry(e)
	return gen.RewindTrack{Id: t.Id, Name: t.Name, Cover: t.Cover, Artist: t.Artist, Credit: t.Credit}
}

func (o cardWriter) release(e rewind.Entry) gen.RewindRelease {
	r := o.releaseEntry(e)
	return gen.RewindRelease{Id: r.Id, Name: r.Name, Cover: r.Cover, Artist: r.Artist, Compilation: r.Compilation}
}

func (o cardWriter) artistEntry(e rewind.Entry) gen.ArtistEntry { return artistEntry(e, o.covers) }
func (o cardWriter) trackEntry(e rewind.Entry) gen.TrackEntry   { return trackEntry(e, o.covers) }
func (o cardWriter) releaseEntry(e rewind.Entry) gen.ReleaseEntry {
	return releaseEntry(e, o.covers)
}

func (o cardWriter) topArtists(c rewind.TopArtists) gen.RewindTopArtists {
	return gen.RewindTopArtists{Artists: each(c.Entries, o.artistEntry), Share: c.Share, Since: known(c.Since)}
}

// coverWall stays out while covers are switched off.
func (o cardWriter) coverWall(entries []rewind.Entry) *[]gen.RewindRelease {
	var wall []gen.RewindRelease
	for _, e := range entries {
		if r := o.release(e); r.Cover != nil {
			wall = append(wall, r)
		}
	}
	if len(wall) < domain.WallLeast {
		return nil
	}
	return &wall
}

func (o cardWriter) breakdown(b rewind.Breakdown) gen.RewindBreakdown {
	return gen.RewindBreakdown{By: gen.RewindBreakdownBy(b.By), Bars: each(b.Bars, func(b rewind.Bar) gen.RewindBar {
		return gen.RewindBar{Of: b.Of, Plays: b.Plays, DurationMs: b.DurationMS, Track: card(b.Track, o.track)}
	})}
}

func (o cardWriter) artistPlays(e rewind.Entry) gen.RewindArtistPlays {
	return gen.RewindArtistPlays{Artist: o.artist(e), Plays: e.Plays}
}

func (o cardWriter) discoveries(d rewind.Discoveries) gen.RewindDiscoveries {
	return gen.RewindDiscoveries{
		Artists: d.Artists, Releases: d.Releases, Tracks: d.Tracks,
		Find: card(d.Find, o.artistPlays), Top: each(d.Top, o.artistPlays),
	}
}

func (o cardWriter) climbers(c rewind.Climbers) gen.RewindClimbers {
	return gen.RewindClimbers{In: each(c.In, o.move), Out: each(c.Out, o.move)}
}

func (o cardWriter) move(m rewind.Move) gen.RewindMove {
	return gen.RewindMove{Artist: o.artist(m.Artist), Was: m.Was, Now: m.Now}
}

func (o cardWriter) onRepeat(r rewind.OnRepeat) gen.RewindOnRepeat {
	return gen.RewindOnRepeat{Track: o.track(r.Track), Plays: r.Track.Plays, Week: known(r.Week)}
}

func (o cardWriter) comeback(c rewind.Comeback) gen.RewindComeback {
	return gen.RewindComeback{Artist: o.artist(c.Artist), Months: int64(c.Months), Last: known(c.Last), Back: known(c.Back)}
}

func (o cardWriter) milestones(m rewind.Milestones) gen.RewindMilestones {
	return gen.RewindMilestones{
		Plays: each(m.Plays, func(m rewind.PlayMilestone) gen.RewindPlayMilestone {
			return gen.RewindPlayMilestone{Plays: m.Plays, Date: known(m.Date), Track: card(m.Track, o.track)}
		}),
		Minutes: each(m.Minutes, func(m rewind.MinuteMilestone) gen.RewindMinuteMilestone {
			return gen.RewindMinuteMilestone{Minutes: m.Minutes, Date: known(m.Date)}
		}),
	}
}

func topDays(t rewind.TopDays) gen.RewindTopDays {
	return gen.RewindTopDays{Streak: streak(t.Streak, true), Days: each(t.Days, func(d domain.Day) gen.RewindDay {
		return gen.RewindDay{Date: openapi_types.Date{Time: timeframe.DayTime(d.Day)}, Plays: d.Plays, DurationMs: d.DurationMS}
	})}
}

func (o cardWriter) duo(d rewind.Duo) gen.RewindDuo {
	return gen.RewindDuo{Artists: []gen.RewindArtist{o.artist(d.A), o.artist(d.B)}, Plays: d.Plays}
}

func diversity(d rewind.Diversity) gen.RewindDiversity {
	return gen.RewindDiversity{Share: d.Share, Top: int64(d.Top), PlayedOnce: d.PlayedOnce}
}

func (o cardWriter) artistMilestone(m rewind.Milestone) gen.RewindArtistMilestone {
	return gen.RewindArtistMilestone{Artist: o.artist(m.Entry), Plays: m.Plays, Date: known(m.Date)}
}

func (o cardWriter) releaseMilestone(m rewind.Milestone) gen.RewindReleaseMilestone {
	return gen.RewindReleaseMilestone{Release: o.release(m.Entry), Plays: m.Plays, Date: known(m.Date)}
}

func (o cardWriter) trackMilestone(m rewind.Milestone) gen.RewindTrackMilestone {
	return gen.RewindTrackMilestone{Track: o.track(m.Entry), Plays: m.Plays, Date: known(m.Date)}
}

func (o cardWriter) deepDive(d rewind.DeepDive) gen.RewindDeepDive {
	return gen.RewindDeepDive{Release: o.release(d.Release), Tracks: d.Tracks}
}

func (o cardWriter) loyal(l rewind.Loyal) gen.RewindLoyal {
	return gen.RewindLoyal{Artists: each(l.Artists, o.artist), Count: int64(l.Count), Parts: int64(l.Parts)}
}

func (o cardWriter) binge(b rewind.Binge) gen.RewindBinge {
	return gen.RewindBinge{Artist: o.artist(b.Artist), Plays: b.Artist.Plays, Date: known(b.Date)}
}

func session(s rewind.Session) gen.RewindSession {
	return gen.RewindSession{Seconds: s.Seconds, Plays: s.Plays, Date: known(s.Date)}
}

func (o cardWriter) bookends(b rewind.Bookends) gen.RewindBookends {
	return gen.RewindBookends{First: o.listen(b.First), Last: card(b.Last, o.listen)}
}

func (o cardWriter) listen(l rewind.Listen) gen.RewindListen {
	return gen.RewindListen{Track: o.track(l.Track), At: time.Unix(l.At, 0).UTC().Format("2006-01-02T15:04:05")}
}
