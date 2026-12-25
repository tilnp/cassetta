package rewind

import (
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

func at(t *testing.T, s string) int64 {
	t.Helper()
	v, err := time.Parse(time.DateTime, s)
	if err != nil {
		t.Fatal(err)
	}
	return v.Unix()
}

func history(cat Catalog, plays []Play) *History {
	s := NewHistoryScan(cat)
	for _, p := range plays {
		s.Add(p)
	}
	return s.Result()
}

// repeat is n plays of p, a minute apart, from its time on.
func repeat(p Play, n int) []Play {
	out := make([]Play, n)
	for i := range out {
		out[i] = p
		out[i].At += int64(i) * 60
	}
	return out
}

func TestHistoryIsEmptyWithoutListens(t *testing.T) {
	if h := history(Catalog{}, nil); !reflect.DeepEqual(h, &History{}) {
		t.Fatalf("no listens: %+v", h)
	}
}

func TestHistoryMilestones(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {10, 11}}}
	start := at(t, "2024-01-01 00:00:00")
	plays := repeat(Play{At: start, Track: 5, Release: 7, Credit: 1, DurationMS: 6 * 60_000}, 5000)
	h := history(cat, plays)
	when := func(n int64) int64 { return start + (n-1)*60 }
	if want := []PlayMark{{1000, when(1000), 5, 1}, {5000, when(5000), 5, 1}}; !slices.Equal(h.PlayMarks, want) {
		t.Errorf("plays: %v, want %v", h.PlayMarks, want)
	}
	// 6 minutes each: 10,000 minutes are full with the 1,667th.
	if want := []MinuteMark{{10_000, when(1667)}, {25_000, when(4167)}}; !slices.Equal(h.MinuteMarks, want) {
		t.Errorf("minutes: %v, want %v", h.MinuteMarks, want)
	}
	marks := func(id int64, at ...int64) (out []Mark) {
		for _, n := range at {
			out = append(out, Mark{id, n, when(n)})
		}
		return out
	}
	if want := marks(7, 50, 100, 250, 500, 1000, 1500, 2000, 2500, 3000, 3500, 4000, 4500, 5000); !slices.Equal(h.ReleaseMarks, want) {
		t.Errorf("albums: %v, want %v", h.ReleaseMarks, want)
	}
	if got := h.TrackMarks[:5]; !slices.Equal(got, marks(5, 25, 50, 100, 200, 300)) {
		t.Errorf("tracks: %v", got)
	}
	var tenth []Mark // both credited artists reach each threshold with the same play
	for _, m := range h.ArtistMarks {
		if m.ID == 10 {
			tenth = append(tenth, m)
		}
	}
	if want := marks(10, 100, 250, 500, 1000, 2000, 3000, 4000, 5000); !slices.Equal(tenth, want) || len(h.ArtistMarks) != 2*len(want) {
		t.Errorf("artists: %v", h.ArtistMarks)
	}
}

// One long listen can pass several thresholds at once; reaching one exactly is enough.
func TestHistoryMinuteMilestonesPassedAtOnce(t *testing.T) {
	h := history(Catalog{}, []Play{{At: 60, Track: 1, Credit: 1, DurationMS: 50_000 * 60_000}})
	if want := []MinuteMark{{10_000, 60}, {25_000, 60}, {50_000, 60}}; !slices.Equal(h.MinuteMarks, want) {
		t.Fatalf("%v, want %v", h.MinuteMarks, want)
	}
}

func TestHistoryGaps(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {10}}}
	for _, tc := range []struct {
		name         string
		before       int
		last, back   string
		after        int
		want         bool
		wantReturned int
	}{
		{"six months to the second", 10, "2024-01-15 10:00:00", "2024-07-15 10:00:00", 5, true, 0},
		{"a second short", 10, "2024-01-15 10:00:00", "2024-07-15 09:59:59", 5, false, 0},
		{"a day the month doesn't have", 10, "2023-08-31 10:00:00", "2024-02-29 10:00:00", 5, true, 0},
		{"nine plays before", 9, "2024-01-15 10:00:00", "2024-12-15 10:00:00", 5, false, 0},
		{"four plays after", 10, "2024-01-15 10:00:00", "2024-12-15 10:00:00", 4, false, 0},
	} {
		last, back := at(t, tc.last), at(t, tc.back)
		plays := repeat(Play{At: last - int64(tc.before-1)*60, Track: 1, Credit: 1}, tc.before)
		plays = append(plays, repeat(Play{At: back, Track: 1, Credit: 1}, tc.after)...)
		var want []Gap
		if tc.want {
			want = []Gap{{Artist: 10, Last: last, Back: back, Fifth: back + 4*60}}
		}
		if got := history(cat, plays).Gaps; !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", tc.name, got, want)
		}
	}
}

func TestGapMonths(t *testing.T) {
	for _, tc := range []struct {
		last, back string
		want       int
	}{
		{"2024-01-15 10:00:00", "2024-07-15 10:00:00", 6},
		{"2024-01-15 10:00:00", "2024-08-15 09:59:59", 6},
		{"2023-08-31 10:00:00", "2024-02-29 10:00:00", 6},
		{"2021-11-20 10:00:00", "2024-02-19 10:00:00", 26},
	} {
		if got := (Gap{Last: at(t, tc.last), Back: at(t, tc.back)}).Months(); got != tc.want {
			t.Errorf("%s to %s: %d months, want %d", tc.last, tc.back, got, tc.want)
		}
	}
}

// TestHistory: the one pass finds what a plain recount of each entity's listens finds, for random listens with hidden
// artists, albums and tracks, several artists in a credit, listens without an album and at the same second.
func TestHistory(t *testing.T) {
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 12)) //nolint:gosec // a repeatable test, not a secret
		cat, plays := randomListens(r)
		got, want := history(cat, plays), recount(cat, plays)
		gv, wv := reflect.ValueOf(*got), reflect.ValueOf(*want)
		for i := range gv.NumField() {
			if g, w := gv.Field(i).Interface(), wv.Field(i).Interface(); !reflect.DeepEqual(g, w) {
				t.Fatalf("seed %d: %s:\n%v\nwant\n%v", seed, gv.Type().Field(i).Name, g, w)
			}
		}
	}
}

func randomListens(r *rand.Rand) (Catalog, []Play) {
	cat := Catalog{
		Credits: map[int64][]int64{}, HiddenArtists: map[int64]struct{}{}, HiddenReleases: map[int64]struct{}{}, HiddenTracks: map[int64]struct{}{},
	}
	artists, credits, releases, tracks := 1+r.Int64N(12), 1+r.Int64N(20), 1+r.Int64N(20), 1+r.Int64N(60)
	for c := range credits {
		ids := r.Perm(int(artists))[:1+r.IntN(min(3, int(artists)))]
		for _, a := range ids {
			cat.Credits[c+1] = append(cat.Credits[c+1], int64(a+1))
		}
	}
	for a := int64(100); a < 200; a++ { // heard once or twice
		cat.Credits[a] = []int64{a}
	}
	hide := func(set map[int64]struct{}, n int64) {
		for id := range n {
			if r.IntN(6) == 0 {
				set[id+1] = struct{}{}
			}
		}
	}
	hide(cat.HiddenArtists, artists)
	hide(cat.HiddenReleases, releases)
	hide(cat.HiddenTracks, tracks)
	plays := make([]Play, r.IntN(6000))
	now := int64(1_600_000_000)
	for i := range plays {
		switch r.IntN(100) {
		case 0:
			now += r.Int64N(400 * 86400) // a break, some longer than half a year
		case 1, 2, 3: // the same second
		default:
			now += r.Int64N(5000)
		}
		plays[i] = Play{
			At: now, Track: 1 + r.Int64N(1+r.Int64N(tracks)), Release: r.Int64N(releases + 1), Credit: 1 + r.Int64N(1+r.Int64N(credits)),
			DurationMS: r.Int64N(20 * 60_000),
		}
		if r.IntN(100) == 0 {
			plays[i].Credit = 100 + r.Int64N(100)
		}
	}
	return cat, plays
}

// recount finds the same by looking at each entity on its own, slowly.
func recount(cat Catalog, plays []Play) *History {
	h := &History{Plays: int64(len(plays))}
	if len(plays) == 0 {
		return h
	}
	h.First = plays[0]
	heard := func(of func(Play) []int64) map[int64][]int64 { // an entity's times
		m := map[int64][]int64{}
		for _, p := range plays {
			for _, id := range of(p) {
				m[id] = append(m[id], p.At)
			}
		}
		return m
	}
	artists := heard(func(p Play) []int64 { return cat.Credits[p.Credit] })
	tracks := heard(func(p Play) []int64 { return []int64{p.Track} })
	releases := heard(func(p Play) []int64 {
		if p.Release == 0 {
			return nil
		}
		return []int64{p.Release}
	})

	days := map[int64]*NewDay{}
	news := func(m map[int64][]int64, hidden map[int64]struct{}, count func(*NewDay) *Counts) {
		for id, ts := range m {
			day := ts[0] / 86400
			if days[day] == nil {
				days[day] = &NewDay{Day: day}
			}
			count(days[day]).All++
			if _, ok := hidden[id]; !ok {
				count(days[day]).Shown++
			}
		}
	}
	news(artists, cat.HiddenArtists, func(d *NewDay) *Counts { return &d.Artists })
	news(releases, cat.HiddenReleases, func(d *NewDay) *Counts { return &d.Releases })
	news(tracks, cat.HiddenTracks, func(d *NewDay) *Counts { return &d.Tracks })
	for _, day := range slices.Sorted(maps.Keys(days)) {
		h.NewDays = append(h.NewDays, *days[day])
	}
	withPlays := map[int64]struct{}{}
	for _, p := range plays {
		withPlays[timeframe.DayOf(p.At)] = struct{}{}
	}
	h.Days = slices.Sorted(maps.Keys(withPlays))

	marks := func(m map[int64][]int64, hidden map[int64]struct{}, thresholds []int64) (out []Mark) {
		for id, ts := range m {
			if _, ok := hidden[id]; ok {
				continue
			}
			for _, n := range thresholds {
				if int64(len(ts)) >= n {
					out = append(out, Mark{id, n, ts[n-1]})
				}
			}
		}
		slices.SortFunc(out, compareMarks)
		return out
	}
	h.ArtistMarks = marks(artists, cat.HiddenArtists, []int64{100, 250, 500, 1000, 2000, 3000, 4000, 5000, 6000})
	h.ReleaseMarks = marks(releases, cat.HiddenReleases, []int64{50, 100, 250, 500, 1000, 1500, 2000, 2500, 3000, 3500, 4000, 4500, 5000, 5500, 6000})
	every100 := []int64{25, 50}
	for n := int64(100); n <= 6000; n += 100 {
		every100 = append(every100, n)
	}
	h.TrackMarks = marks(tracks, cat.HiddenTracks, every100)

	for id, ts := range artists {
		if _, ok := cat.HiddenArtists[id]; ok {
			continue
		}
		h.Artists = append(h.Artists, First{id, ts[0]})
		for i := 10; i+4 < len(ts); i++ {
			if !time.Unix(ts[i], 0).UTC().Before(halfYearLater(ts[i-1])) {
				h.Gaps = append(h.Gaps, Gap{Artist: id, Last: ts[i-1], Back: ts[i], Fifth: ts[i+4]})
			}
		}
	}
	slices.SortFunc(h.Artists, compareFirsts)
	slices.SortFunc(h.Gaps, compareGaps)

	for i, p := range plays {
		if n := int64(i + 1); n == 1000 || n == 5000 {
			h.PlayMarks = append(h.PlayMarks, PlayMark{n, p.At, p.Track, p.Credit})
		}
	}
	for _, m := range []int64{10_000, 25_000, 50_000, 100_000} {
		var sum int64
		for _, p := range plays {
			if sum += p.DurationMS; sum >= m*60_000 {
				h.MinuteMarks = append(h.MinuteMarks, MinuteMark{m, p.At})
				break
			}
		}
	}
	return h
}

// halfYearLater, by hand: the same day and clock six months on, or that month's last day.
func halfYearLater(ts int64) time.Time {
	t := time.Unix(ts, 0).UTC()
	for d := t.Day(); ; d-- {
		if u := time.Date(t.Year(), t.Month()+6, d, t.Hour(), t.Minute(), t.Second(), 0, time.UTC); u.Day() == d {
			return u
		}
	}
}
