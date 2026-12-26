package rewind

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Play is one counted listen as Rewind reads it: its local time, its track, its release (0 without one), its credit and
// its length (0 when unknown).
type Play struct {
	At, Track, Release, Credit, DurationMS int64
}

// Catalog is what the plays' ids say: the artists of each credit, and what is hidden (ADR-0012), a track or a release
// filed under a hidden artist included. Hidden entities count in every sum, but no ranked card names one.
type Catalog struct {
	Credits                                     map[int64][]int64
	HiddenArtists, HiddenReleases, HiddenTracks map[int64]struct{}
	Bytes                                       int // about how much memory it takes
}

// History is what a period's cards need from every counted listen, also those outside the period (ADR-0033). It names no
// hidden entity, except in First and PlayMarks, which only the admin sees.
type History struct {
	Plays       int64
	First       Play     // the first listen ever; zero without listens
	Days        []int64  // the days with a listen
	Artists     []First  // when each artist was first heard, in that order
	NewDays     []NewDay // the days on which something was heard for the first time
	Gaps        []Gap    // by the time the artist came back
	PlayMarks   []PlayMark
	MinuteMarks []MinuteMark
	// Each entity's milestones by the time they were reached.
	ArtistMarks, ReleaseMarks, TrackMarks []Mark
}

// First is when an entity was first heard.
type First struct {
	ID, At int64
}

// Counts are entities counted both ways: all of them, and those a guest may know of.
type Counts struct {
	All, Shown int64
}

// NewDay is how many entities were first heard on a local day.
type NewDay struct {
	Day                       int64
	Artists, Releases, Tracks Counts
}

// Gap is an artist's return after at least gapMonths: the last listen before it, the first one after it, and the
// playsAfter-th one after it.
type Gap struct {
	Artist, Last, Back, Fifth int64
}

// Months is how many whole months the gap lasted.
func (g Gap) Months() int {
	from, to := time.Unix(g.Last, 0).UTC(), time.Unix(g.Back, 0).UTC()
	n := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	if monthsLater(g.Last, n) > g.Back {
		n--
	}
	return n
}

// PlayMark is a milestone of all plays: the listen that reached it.
type PlayMark struct {
	Plays, At, Track, Credit int64
}

// MinuteMark is a milestone of the listening time, in minutes, reached with the listen at At.
type MinuteMark struct {
	Minutes, At int64
}

// Mark is an entity's milestone.
type Mark struct {
	ID, Plays, At int64
}

// A comeback (ADR-0033): so many months without the artist, after so many plays and before so many more.
const (
	gapMonths   = 6
	playsBefore = 10
	playsAfter  = 5
)

// shortestGap is less than any gapMonths in a row (181 days from 28 or 29 August to 28 February): a quick test before
// the calendar's.
const shortestGap = 180 * timeframe.SecondsPerDay

const msPerMinute = 60_000

// ladder is a series of milestones: the steps, then every multiple of then.
type ladder struct {
	steps []int64
	then  int64
}

var (
	playSteps    = ladder{[]int64{1000, 5000, 10_000, 25_000, 50_000}, 50_000}
	minuteSteps  = ladder{[]int64{10_000, 25_000, 50_000, 100_000}, 100_000}
	artistSteps  = ladder{[]int64{100, 250, 500, 1000}, 1000}
	releaseSteps = ladder{[]int64{50, 100, 250, 500}, 500}
	trackSteps   = ladder{[]int64{25, 50, 100}, 100}
)

// after is the first milestone above n.
func (l ladder) after(n int64) int64 {
	for _, s := range l.steps {
		if s > n {
			return s
		}
	}
	return (n/l.then + 1) * l.then
}

// tally counts an entity's plays up to its next milestone.
type tally struct {
	plays, next int64
	hidden      bool
}

type artistTally struct {
	tally
	last int64
	open []int // its gaps, in History.Gaps, that wait for their fifth play
}

// HistoryScan builds a History from every counted listen, added in the order they were heard: by At, then listened_at,
// then recording_msid (ADR-0033).
type HistoryScan struct {
	cat      Catalog
	h        History
	ms       int64
	nextPlay int64
	nextMS   int64
	artists  map[int64]*artistTally
	releases map[int64]*tally
	tracks   map[int64]*tally
}

// NewHistoryScan starts a scan.
func NewHistoryScan(cat Catalog) *HistoryScan {
	return &HistoryScan{
		cat: cat, nextPlay: playSteps.after(0), nextMS: minuteSteps.after(0) * msPerMinute,
		artists: map[int64]*artistTally{}, releases: map[int64]*tally{}, tracks: map[int64]*tally{},
	}
}

// Add takes the next listen.
func (s *HistoryScan) Add(p Play) {
	h := &s.h
	if h.Plays == 0 {
		h.First = p
	}
	if day := timeframe.DayOf(p.At); len(h.Days) == 0 || h.Days[len(h.Days)-1] != day {
		h.Days = append(h.Days, day)
	}
	if h.Plays++; h.Plays == s.nextPlay {
		h.PlayMarks = append(h.PlayMarks, PlayMark{h.Plays, p.At, p.Track, p.Credit})
		s.nextPlay = playSteps.after(h.Plays)
	}
	for s.ms += p.DurationMS; s.ms >= s.nextMS; {
		reached := s.nextMS / msPerMinute
		h.MinuteMarks = append(h.MinuteMarks, MinuteMark{reached, p.At})
		s.nextMS = minuteSteps.after(reached) * msPerMinute
	}
	h.TrackMarks = s.count(s.tracks, p.Track, s.cat.HiddenTracks, trackSteps, p.At, h.TrackMarks, func(d *NewDay) *Counts { return &d.Tracks })
	if p.Release != 0 {
		h.ReleaseMarks = s.count(s.releases, p.Release, s.cat.HiddenReleases, releaseSteps, p.At, h.ReleaseMarks, func(d *NewDay) *Counts { return &d.Releases })
	}
	for _, id := range s.cat.Credits[p.Credit] {
		s.artist(id, p.At)
	}
}

// count takes a play of a track or a release, and appends to marks the milestone it reached.
func (s *HistoryScan) count(all map[int64]*tally, id int64, hidden map[int64]struct{}, steps ladder, at int64, marks []Mark, news func(*NewDay) *Counts) []Mark {
	t := all[id]
	if t == nil {
		_, isHidden := hidden[id]
		t = &tally{next: steps.after(0), hidden: isHidden}
		all[id] = t
		s.isNew(at, isHidden, news)
	}
	if t.plays++; t.plays == t.next {
		t.next = steps.after(t.plays)
		if !t.hidden {
			marks = append(marks, Mark{id, t.plays, at})
		}
	}
	return marks
}

func (s *HistoryScan) artist(id, at int64) {
	h := &s.h
	t := s.artists[id]
	if t == nil {
		_, hidden := s.cat.HiddenArtists[id]
		t = &artistTally{tally: tally{next: artistSteps.after(0), hidden: hidden}, last: at}
		s.artists[id] = t
		s.isNew(at, hidden, func(d *NewDay) *Counts { return &d.Artists })
		if !hidden {
			h.Artists = append(h.Artists, First{id, at})
		}
	}
	if t.hidden {
		return // it is in no card, so nothing else about it matters
	}
	if t.plays >= playsBefore && at-t.last >= shortestGap && at >= monthsLater(t.last, gapMonths) {
		t.open = append(t.open, len(h.Gaps))
		h.Gaps = append(h.Gaps, Gap{Artist: id, Last: t.last, Back: at, Fifth: t.plays + playsAfter}) // until it is reached: the play that will be it
	}
	t.last = at
	if t.plays++; t.plays == t.next {
		t.next = artistSteps.after(t.plays)
		h.ArtistMarks = append(h.ArtistMarks, Mark{id, t.plays, at})
	}
	if len(t.open) > 0 && h.Gaps[t.open[0]].Fifth == t.plays { // the oldest is reached first, and only one per play
		h.Gaps[t.open[0]].Fifth = at
		t.open = t.open[1:]
	}
}

func (s *HistoryScan) isNew(at int64, hidden bool, of func(*NewDay) *Counts) {
	day := timeframe.DayOf(at)
	if n := len(s.h.NewDays); n == 0 || s.h.NewDays[n-1].Day != day {
		s.h.NewDays = append(s.h.NewDays, NewDay{Day: day})
	}
	c := of(&s.h.NewDays[len(s.h.NewDays)-1])
	c.All++
	if !hidden {
		c.Shown++
	}
}

// Result is the history of the listens added. The scan is over then.
func (s *HistoryScan) Result() *History {
	h := s.h
	const never = math.MinInt64
	for _, t := range s.artists {
		for _, i := range t.open { // the artist didn't get to playsAfter plays
			h.Gaps[i].Fifth = never
		}
	}
	h.Gaps = slices.DeleteFunc(h.Gaps, func(g Gap) bool { return g.Fifth == never }) // in place: they can be most of the scan's memory
	// What was heard at one second gets an order that doesn't depend on the order of a credit's artists.
	slices.SortFunc(h.Artists, compareFirsts)
	slices.SortFunc(h.Gaps, compareGaps)
	for _, m := range [][]Mark{h.ArtistMarks, h.ReleaseMarks, h.TrackMarks} {
		slices.SortFunc(m, compareMarks)
	}
	return &h
}

func compareFirsts(a, b First) int { return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID)) }

func compareGaps(a, b Gap) int {
	return cmp.Or(cmp.Compare(a.Back, b.Back), cmp.Compare(a.Artist, b.Artist))
}

func compareMarks(a, b Mark) int {
	return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Plays, b.Plays))
}

// monthsLater is the same day and clock n months on, or that month's last day if it doesn't have the day.
func monthsLater(ts int64, n int) int64 {
	t := time.Unix(ts, 0).UTC()
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1).Unix()
}
