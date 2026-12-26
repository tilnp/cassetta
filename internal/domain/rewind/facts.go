package rewind

import (
	"cmp"
	"context"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Facts are what a period's cards need from the period's own listens (ADR-0033). Like History they name no hidden entity,
// except in First and Last, which only the admin sees. Among equals the one heard first in the period comes first, so
// nothing depends on row ids.
type Facts struct {
	Plays, DurationMS         int64
	Artists, Releases, Tracks Counts
	Days                      []Day     // the days with listens
	Hours                     [24]int64 // plays per hour of the day
	First, Last               Play      // zero without listens
	Buckets                   []Bucket  // a year's months, all time's years, those with listens; none in a week or a month
	Repeat                    Repeat
	Duo                       Duo
	DeepDives                 []DeepDive
	Session                   Session
	Binge                     Binge
	PlayedOnce                Counts   // artists with one play in the period
	NewArtists                []Ranked // the most played of the artists first heard in the period
	TopPlays                  int64    // the plays with at least one of the period's top artists
}

// Day is a local day's plays and listening time.
type Day struct {
	Day, Plays, DurationMS int64
}

// Bucket is a part of the period: its first day, its most played track (0 when only hidden ones were heard) and its
// top artists: every one of rank bucketTop or better, so equals at the end are all in.
type Bucket struct {
	First, Track, TrackPlays int64
	Artists                  []int64
}

// Repeat is the track with the most plays within one ISO week, whose Monday Week is, and when it was first heard in it;
// zero below repeatPlays.
type Repeat struct {
	Track, Plays, Week, First int64
}

// Duo is the two artists credited together most; zero below duoPlays.
type Duo struct {
	A, B, Plays int64
}

// DeepDive is a release and how many different tracks of it were played.
type DeepDive struct {
	Release, Tracks int64
}

// Session is the longest run of listens that began less than sessionGap apart.
type Session struct {
	Start, Seconds, Plays int64
}

// Binge is the longest unbroken run of listens that credit one artist; zero below bingePlays.
type Binge struct {
	Artist, Plays, Start int64
}

// Ranked is an entity and its plays.
type Ranked struct {
	ID, Plays int64
}

// The cards' thresholds (ADR-0033).
const (
	repeatPlays   = 10
	duoPlays      = 10
	bingePlays    = 10
	deepDive      = 5
	bucketTop     = 10
	maxDeepDives  = 5
	maxNewArtists = 5
	sessionGap    = 30 * 60
)

// maxDuoArtists: a credit with more artists than this, hidden ones counted, is a compilation's list and makes no pairs. Pairs grow with the
// square, so a crafted credit of thousands of names would otherwise take all the memory.
const maxDuoArtists = 32

// share counts an entity's plays within the period; seq orders entities by when they were first heard in it.
type share struct {
	plays, seq int64
	hidden     bool
	at         int32 // where duo keeps the artist, from 1
}

func (a *share) before(b *share) bool {
	return cmp.Or(cmp.Compare(b.plays, a.plays), cmp.Compare(a.seq, b.seq)) < 0
}

type run struct {
	plays, start, listen int64 // listen: the last one of the run
}

// inWeek is a track's plays in the current ISO week, and when it was first heard in it.
type inWeek struct{ plays, first int64 }

// PeriodScan collects a period's Facts from its counted listens, added in the order they were heard.
type PeriodScan struct {
	cat      Catalog
	kind     timeframe.Kind
	f        Facts
	seq      int64
	artists  map[int64]*share
	releases map[int64]*share
	tracks   map[int64]*share
	credits  map[int64]*share
	onAlbum  map[[2]int64]struct{} // a release's tracks that were played, hidden ones left out
	perAlbum map[int64]int64       // how many
	runs     map[int64]run         // each artist's latest run

	bucketArtists, bucketTracks map[int64]*share
	weekTracks                  map[int64]inWeek
	week, bucketEnd             int64 // the current ISO week's Monday; the current bucket's last day
	session                     Session
	lastAt                      int64
	members, inBuckets          int // the artists of the credits that can make pairs, and of the buckets that ended: Size counts them
}

// NewPeriodScan starts a scan of a period of the kind.
func NewPeriodScan(cat Catalog, kind timeframe.Kind) *PeriodScan {
	return &PeriodScan{
		cat: cat, kind: kind,
		artists: map[int64]*share{}, releases: map[int64]*share{}, tracks: map[int64]*share{}, credits: map[int64]*share{},
		onAlbum: map[[2]int64]struct{}{}, perAlbum: map[int64]int64{}, runs: map[int64]run{},
		bucketArtists: map[int64]*share{}, bucketTracks: map[int64]*share{}, weekTracks: map[int64]inWeek{},
	}
}

// Add takes the next listen.
func (s *PeriodScan) Add(p Play) {
	f, day := &s.f, timeframe.DayOf(p.At)
	if f.Plays == 0 || day > f.Days[len(f.Days)-1].Day {
		s.newDay(day)
	}
	if f.Plays == 0 {
		f.First = p
	}
	f.Last = p
	f.Plays++
	f.DurationMS += p.DurationMS
	d := &f.Days[len(f.Days)-1]
	d.Plays++
	d.DurationMS += p.DurationMS
	f.Hours[(p.At-day*timeframe.SecondsPerDay)/3600]++
	s.addToSession(p)

	if c := s.count(s.credits, p.Credit, nil); c.plays == 1 && len(s.cat.Credits[p.Credit]) <= maxDuoArtists {
		s.members += len(s.cat.Credits[p.Credit])
	}
	track := s.count(s.tracks, p.Track, s.cat.HiddenTracks)
	if !track.hidden {
		t, ok := s.weekTracks[p.Track]
		if !ok {
			t.first = p.At
		}
		t.plays++
		s.weekTracks[p.Track] = t
		if t.plays >= repeatPlays && ahead(s.tracks, p.Track, t.plays, f.Repeat.Track, f.Repeat.Plays) {
			f.Repeat = Repeat{Track: p.Track, Plays: t.plays, Week: s.week, First: t.first}
		}
		if s.bucketEnd != 0 {
			s.count(s.bucketTracks, p.Track, nil)
		}
	}
	if p.Release != 0 && !s.count(s.releases, p.Release, s.cat.HiddenReleases).hidden && !track.hidden {
		if k := [2]int64{p.Release, p.Track}; !has(s.onAlbum, k) {
			s.onAlbum[k] = struct{}{}
			s.perAlbum[p.Release]++
		}
	}
	for _, id := range s.cat.Credits[p.Credit] {
		if s.count(s.artists, id, s.cat.HiddenArtists).hidden {
			continue
		}
		if s.bucketEnd != 0 {
			s.count(s.bucketArtists, id, nil)
		}
		r := s.runs[id]
		if r.plays == 0 || r.listen != f.Plays-1 {
			r = run{start: p.At}
		}
		r.plays++
		r.listen = f.Plays
		s.runs[id] = r
		if r.plays >= bingePlays && ahead(s.artists, id, r.plays, f.Binge.Artist, f.Binge.Plays) {
			f.Binge = Binge{Artist: id, Plays: r.plays, Start: r.start}
		}
	}
}

// ahead tells whether an entity with these plays comes before the best one so far: more plays, or as many and heard earlier
// in the period. An entity's equal later week or run doesn't replace its earlier one.
func ahead(all map[int64]*share, id, plays, best, bestPlays int64) bool {
	return plays > bestPlays || plays == bestPlays && all[id].seq < all[best].seq
}

func has[K comparable](set map[K]struct{}, k K) bool {
	_, ok := set[k]
	return ok
}

// count takes a play of an entity.
func (s *PeriodScan) count(all map[int64]*share, id int64, hidden map[int64]struct{}) *share {
	e := all[id]
	if e == nil {
		s.seq++
		e = &share{seq: s.seq, hidden: has(hidden, id)}
		all[id] = e
	}
	e.plays++
	return e
}

// newDay begins a day, and with it a week and a bucket when they change.
func (s *PeriodScan) newDay(day int64) {
	if w := Of(timeframe.Week, day); len(s.f.Days) == 0 || w.First != s.week {
		s.week = w.First
		clear(s.weekTracks)
	}
	s.f.Days = append(s.f.Days, Day{Day: day})
	part, ok := map[timeframe.Kind]timeframe.Kind{timeframe.Year: timeframe.Month, timeframe.AllTime: timeframe.Year}[s.kind]
	if !ok || (len(s.f.Buckets) > 0 && day <= s.bucketEnd) {
		return
	}
	s.endBucket()
	b := Of(part, day)
	s.bucketEnd = b.Last
	s.f.Buckets = append(s.f.Buckets, Bucket{First: b.First})
}

func (s *PeriodScan) endBucket() {
	if len(s.f.Buckets) == 0 {
		return
	}
	b := &s.f.Buckets[len(s.f.Buckets)-1]
	if best := ranked(s.bucketTracks, 1); len(best) > 0 {
		b.Track, b.TrackPlays = best[0].ID, best[0].Plays
	}
	for _, a := range ranked(s.bucketArtists, bucketTop) {
		b.Artists = append(b.Artists, a.ID)
	}
	if n := len(b.Artists); n == bucketTop {
		least := s.bucketArtists[b.Artists[n-1]]
		var equals []int64
		for id, a := range s.bucketArtists {
			if a.plays == least.plays && a.seq > least.seq {
				equals = append(equals, id)
			}
		}
		slices.SortFunc(equals, func(x, y int64) int { return cmp.Compare(s.bucketArtists[x].seq, s.bucketArtists[y].seq) })
		b.Artists = append(b.Artists, equals...)
	}
	s.inBuckets += cap(b.Artists)
	clear(s.bucketArtists)
	clear(s.bucketTracks)
}

// ranked are the n most played entities, hidden ones left out.
func ranked(all map[int64]*share, n int) []Ranked {
	ids := make([]int64, 0, n+1)
	for id, e := range all {
		if e.hidden || (len(ids) == n && !e.before(all[ids[n-1]])) {
			continue
		}
		at, _ := slices.BinarySearchFunc(ids, e, func(x int64, e *share) int {
			if all[x].before(e) {
				return -1
			}
			return 1
		})
		ids = slices.Insert(ids, at, id)
		ids = ids[:min(len(ids), n)]
	}
	var out []Ranked
	for _, id := range ids {
		out = append(out, Ranked{ID: id, Plays: all[id].plays})
	}
	return out
}

// addToSession takes the next listen of the session, or the first of another. A session lasts from its first listen to the end
// of its last one, which counts for at most sessionGap: a listen with an absurd length is no session on its own.
func (s *PeriodScan) addToSession(p Play) {
	if s.f.Plays > 1 && p.At-s.lastAt >= sessionGap {
		s.endSession()
		s.session = Session{}
	}
	if s.session.Plays == 0 {
		s.session.Start = p.At
	}
	s.lastAt = p.At
	s.session.Plays++
	s.session.Seconds = p.At - s.session.Start + min(p.DurationMS/1000, sessionGap)
}

// endSession keeps the session if it is the longest so far. Only once it is over: a long track that was skipped counts up to the
// next one.
func (s *PeriodScan) endSession() {
	if s.f.Session.Plays == 0 || s.session.Seconds > s.f.Session.Seconds {
		s.f.Session = s.session
	}
}

// Standing is an artist's plays and rank among the shown ones, as in a top list: 1 + how many have more; 0 when it wasn't
// played.
type Standing struct {
	ID, Plays, Rank int64
}

// Standings are the artists' standings, in the order asked for.
func (s *PeriodScan) Standings(ids []int64) []Standing {
	var shown []int64 // the plays of each shown artist, the most first
	for _, a := range s.artists {
		if !a.hidden {
			shown = append(shown, a.plays)
		}
	}
	slices.SortFunc(shown, func(x, y int64) int { return cmp.Compare(y, x) })
	out := make([]Standing, len(ids))
	for i, id := range ids {
		out[i].ID = id
		if a := s.artists[id]; a != nil && !a.hidden {
			more, _ := slices.BinarySearchFunc(shown, a.plays, func(x, plays int64) int { return cmp.Compare(plays, x) })
			out[i].Plays, out[i].Rank = a.plays, int64(more)+1
		}
	}
	return out
}

// Leading are the standings of the first n of the artists, by rank; those without one are left out.
func (s *PeriodScan) Leading(ids []int64, n int) []Standing {
	all := slices.DeleteFunc(s.Standings(ids), func(a Standing) bool { return a.Rank == 0 })
	slices.SortFunc(all, func(a, b Standing) int {
		return cmp.Or(cmp.Compare(a.Rank, b.Rank), cmp.Compare(s.artists[a.ID].seq, s.artists[b.ID].seq))
	})
	return slices.Clone(all[:min(n, len(all))])
}

// Result is the facts of the listens added. news are the artists first heard in the period, top the period's top artists.
// The scan is over then. It ends early only with its context.
func (s *PeriodScan) Result(ctx context.Context, news []First, top []int64) (*Facts, error) {
	s.endBucket()
	s.endSession()
	f := s.f
	f.Artists, f.Releases, f.Tracks = counts(s.artists), counts(s.releases), counts(s.tracks)
	for _, a := range s.artists {
		if a.plays == 1 {
			f.PlayedOnce.All++
			if !a.hidden {
				f.PlayedOnce.Shown++
			}
		}
	}
	var err error
	if f.Duo, err = s.duo(ctx); err != nil {
		return nil, err
	}
	albums := map[int64]*share{}
	for id, n := range s.perAlbum {
		if n >= deepDive {
			albums[id] = &share{plays: n, seq: s.releases[id].seq}
		}
	}
	for _, r := range ranked(albums, maxDeepDives) {
		f.DeepDives = append(f.DeepDives, DeepDive{Release: r.ID, Tracks: r.Plays})
	}
	fresh := map[int64]*share{}
	for _, n := range news {
		if a := s.artists[n.ID]; a != nil {
			fresh[n.ID] = a
		}
	}
	f.NewArtists = ranked(fresh, maxNewArtists)
	for id, c := range s.credits {
		if slices.ContainsFunc(s.cat.Credits[id], func(a int64) bool { return slices.Contains(top, a) }) {
			f.TopPlays += c.plays
		}
	}
	return &f, nil
}

func counts(all map[int64]*share) (c Counts) {
	for _, e := range all {
		c.All++
		if !e.hidden {
			c.Shown++
		}
	}
	return c
}

// duo counts the pairs of one artist after the other, so that never all of them are in memory: there can be hundreds per credit.
// The artists that can be a duo (shown ones with enough plays) are numbered, and lists of those numbers say who is in which credit:
// the work is that of the pairs there are, the memory what Size counts for it.
func (s *PeriodScan) duo(ctx context.Context) (best Duo, err error) {
	type credit struct {
		plays, seq int64
		end        int // of its artists in members
	}
	var ids []int64 // of each numbered artist
	credits := make([]credit, 0, len(s.credits))
	members := make([]int32, 0, s.members)
	for id, c := range s.credits {
		artists := s.cat.Credits[id]
		if len(artists) > maxDuoArtists {
			continue
		}
		from := len(members)
		for _, a := range artists {
			e := s.artists[a]
			if e.hidden || e.plays < duoPlays {
				continue
			}
			if e.at == 0 {
				ids = append(ids, a)
				e.at = int32(len(ids)) //nolint:gosec // MaxBytes allows far fewer artists
			}
			members = append(members, e.at-1)
		}
		if len(members)-from < 2 {
			members = members[:from]
			continue
		}
		credits = append(credits, credit{c.plays, c.seq, len(members)})
	}
	of := func(c int32) []int32 {
		if c == 0 {
			return members[:credits[0].end]
		}
		return members[credits[c-1].end:credits[c].end]
	}
	// The credits of artist a are in[ends[a-1]:ends[a]].
	ends := make([]int, len(ids))
	for _, a := range members {
		ends[a]++
	}
	for a := 1; a < len(ends); a++ {
		ends[a] += ends[a-1]
	}
	in := make([]int32, len(members))
	for c := int32(len(credits)) - 1; c >= 0; c-- { //nolint:gosec // as above
		for _, a := range of(c) {
			ends[a]--
			in[ends[a]] = c
		}
	}

	var with share
	pairs := make([]share, len(ids))   // of an artist and each one with a higher number
	var others []int32                 // those it has
	for one := range int32(len(ids)) { //nolint:gosec // as above
		to := len(in)
		if int(one)+1 < len(ends) {
			to = ends[one+1]
		}
		for i, c := range in[ends[one]:to] {
			if i%1024 == 0 && ctx.Err() != nil {
				return Duo{}, ctx.Err()
			}
			for _, other := range of(c) {
				if other <= one {
					continue
				}
				p := &pairs[other]
				if p.plays == 0 {
					others = append(others, other)
				}
				if p.plays == 0 || credits[c].seq < p.seq {
					p.seq = credits[c].seq
				}
				p.plays += credits[c].plays
			}
		}
		for _, other := range others {
			p := pairs[other]
			pairs[other] = share{}
			if p.plays < duoPlays {
				continue
			}
			// Several pairs of one credit are equals too: then their artists' own order decides.
			a, b := ids[one], ids[other]
			if s.artists[b].seq < s.artists[a].seq {
				a, b = b, a
			}
			if best.Plays == 0 || p.before(&with) || (p.plays == with.plays && p.seq == with.seq &&
				cmp.Or(cmp.Compare(s.artists[a].seq, s.artists[best.A].seq), cmp.Compare(s.artists[b].seq, s.artists[best.B].seq)) < 0) {
				best, with = Duo{A: a, B: b, Plays: p.plays}, p
			}
		}
		others = others[:0]
	}
	return best, nil
}
