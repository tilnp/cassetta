package rewind

import (
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

func facts(cat Catalog, kind timeframe.Kind, plays []Play, news []First, top []int64) *Facts {
	s := NewPeriodScan(cat, kind)
	for _, p := range plays {
		s.Add(p)
	}
	f, err := s.Result(context.Background(), news, top)
	if err != nil {
		panic(err)
	}
	return f
}

func TestFactsAreEmptyWithoutListens(t *testing.T) {
	if f := facts(Catalog{}, timeframe.Year, nil, nil, nil); !reflect.DeepEqual(f, &Facts{}) {
		t.Fatalf("no listens: %+v", f)
	}
}

// TestPeriodScan: the one pass finds what a plain recount finds, one question at a time, for random listens.
func TestPeriodScan(t *testing.T) {
	seen := map[string]int{} // what the random listens had, so that the comparison means something
	for seed := range uint64(80) {
		r := rand.New(rand.NewPCG(seed, 13)) //nolint:gosec // a repeatable test, not a secret
		cat, plays := randomListens(r)
		kind := []timeframe.Kind{timeframe.AllTime, timeframe.Year, timeframe.Month, timeframe.Week}[seed%4]
		if len(plays) > 0 && kind != timeframe.AllTime { // the busiest period of its kind
			per := map[int64][]Play{}
			var best []Play
			for _, p := range plays {
				first := Of(kind, timeframe.DayOf(p.At)).First
				if per[first] = append(per[first], p); len(per[first]) > len(best) {
					best = per[first]
				}
			}
			plays = best
		}
		var news []First
		var top []int64
		for a := range int64(13) {
			if !has(cat.HiddenArtists, a) && r.IntN(2) == 0 {
				news = append(news, First{ID: a})
				top = append(top, a)
			}
		}
		got, want := facts(cat, kind, plays, news, top), recountFacts(cat, kind, plays, news, top)
		gv, wv := reflect.ValueOf(*got), reflect.ValueOf(*want)
		for i := range gv.NumField() {
			name := gv.Type().Field(i).Name
			if g, w := gv.Field(i).Interface(), wv.Field(i).Interface(); !reflect.DeepEqual(g, w) {
				t.Fatalf("seed %d, %s: %s:\n%v\nwant\n%v", seed, kind, name, g, w)
			}
			if !wv.Field(i).IsZero() {
				seen[name]++
			}
		}
	}
	for i := range reflect.TypeFor[Facts]().NumField() {
		if name := reflect.TypeFor[Facts]().Field(i).Name; seen[name] < 10 {
			t.Errorf("only %d of the random periods had %s", seen[name], name)
		}
	}
}

// recountFacts answers each question on its own, slowly.
func recountFacts(cat Catalog, kind timeframe.Kind, plays []Play, news []First, top []int64) *Facts {
	f := &Facts{}
	if len(plays) == 0 {
		return f
	}
	f.First, f.Last, f.Plays = plays[0], plays[len(plays)-1], int64(len(plays))
	artistsOf := func(p Play) []int64 { return cat.Credits[p.Credit] }
	trackOf := func(p Play) []int64 { return []int64{p.Track} }
	releaseOf := func(p Play) []int64 {
		if p.Release == 0 {
			return nil
		}
		return []int64{p.Release}
	}
	// chart is every shown entity by plays, equals in the order they were first heard.
	chart := func(plays []Play, of func(Play) []int64, hidden map[int64]struct{}) (out []Ranked) {
		at := map[int64]int{}
		for _, p := range plays {
			for _, id := range of(p) {
				if has(hidden, id) {
					continue
				}
				if _, ok := at[id]; !ok {
					at[id] = len(out)
					out = append(out, Ranked{ID: id})
				}
				out[at[id]].Plays++
			}
		}
		slices.SortStableFunc(out, func(a, b Ranked) int { return cmp.Compare(b.Plays, a.Plays) })
		return out
	}
	both := func(of func(Play) []int64, hidden map[int64]struct{}, keep func(Ranked) bool) (c Counts) {
		for _, e := range chart(plays, of, nil) {
			if keep(e) {
				c.All++
				if !has(hidden, e.ID) {
					c.Shown++
				}
			}
		}
		return c
	}
	every := func(Ranked) bool { return true }
	f.Artists, f.Releases, f.Tracks = both(artistsOf, cat.HiddenArtists, every), both(releaseOf, cat.HiddenReleases, every), both(trackOf, cat.HiddenTracks, every)
	f.PlayedOnce = both(artistsOf, cat.HiddenArtists, func(e Ranked) bool { return e.Plays == 1 })

	perDay := map[int64][]Play{}
	for _, p := range plays {
		f.DurationMS += p.DurationMS
		perDay[p.At/86400] = append(perDay[p.At/86400], p)
		f.Hours[p.At%86400/3600]++
		if slices.ContainsFunc(artistsOf(p), func(a int64) bool { return slices.Contains(top, a) }) {
			f.TopPlays++
		}
	}
	for day := plays[0].At / 86400; day <= f.Last.At/86400; day++ {
		if ps := perDay[day]; ps != nil {
			d := Day{Day: day, Plays: int64(len(ps))}
			for _, p := range ps {
				d.DurationMS += p.DurationMS
			}
			f.Days = append(f.Days, d)
		}
	}

	within := func(kind timeframe.Kind) (out [][]Play, firsts []int64) { // the plays of each part of the period
		for _, p := range plays {
			first := Of(kind, p.At/86400).First
			if len(firsts) == 0 || firsts[len(firsts)-1] != first {
				out, firsts = append(out, nil), append(firsts, first)
			}
			out[len(out)-1] = append(out[len(out)-1], p)
		}
		return out, firsts
	}
	if part := map[timeframe.Kind]timeframe.Kind{timeframe.Year: timeframe.Month, timeframe.AllTime: timeframe.Year}[kind]; part != "" {
		parts, firsts := within(part)
		for i, ps := range parts {
			b := Bucket{First: firsts[i]}
			if c := chart(ps, trackOf, cat.HiddenTracks); len(c) > 0 {
				b.Track, b.TrackPlays = c[0].ID, c[0].Plays
			}
			c := chart(ps, artistsOf, cat.HiddenArtists)
			for j, a := range c {
				if j < 10 || a.Plays == c[9].Plays {
					b.Artists = append(b.Artists, a.ID)
				}
			}
			f.Buckets = append(f.Buckets, b)
		}
	}
	weeks, mondays := within(timeframe.Week)
	firstOf := func(track int64) int { return slices.IndexFunc(plays, func(p Play) bool { return p.Track == track }) }
	for i, ps := range weeks { // of equals the track heard first in the period
		for _, c := range chart(ps, trackOf, cat.HiddenTracks) {
			if more := cmp.Compare(c.Plays, f.Repeat.Plays); c.Plays >= 10 && (more > 0 || more == 0 && firstOf(c.ID) < firstOf(f.Repeat.Track)) {
				at := ps[slices.IndexFunc(ps, func(p Play) bool { return p.Track == c.ID })].At
				f.Repeat = Repeat{Track: c.ID, Plays: c.Plays, Week: mondays[i], First: at}
			}
		}
	}

	type pair struct{ a, b int64 }
	order := map[int64]int{}
	for _, p := range plays {
		for _, a := range artistsOf(p) {
			if _, ok := order[a]; !ok {
				order[a] = len(order)
			}
		}
	}
	var pairs []pair
	plays2 := map[pair]int64{}
	for _, p := range plays {
		var now []pair
		for _, a := range artistsOf(p) {
			for _, b := range artistsOf(p) {
				if order[a] < order[b] && !has(cat.HiddenArtists, a) && !has(cat.HiddenArtists, b) {
					if plays2[pair{a, b}]++; plays2[pair{a, b}] == 1 {
						now = append(now, pair{a, b})
					}
				}
			}
		}
		slices.SortFunc(now, func(x, y pair) int {
			return cmp.Or(cmp.Compare(order[x.a], order[y.a]), cmp.Compare(order[x.b], order[y.b]))
		})
		pairs = append(pairs, now...)
	}
	for _, p := range pairs {
		if n := plays2[p]; n >= 10 && n > f.Duo.Plays {
			f.Duo = Duo{A: p.a, B: p.b, Plays: n}
		}
	}

	for _, r := range chart(plays, releaseOf, cat.HiddenReleases) {
		tracks := map[int64]struct{}{}
		for _, p := range plays {
			if p.Release == r.ID && !has(cat.HiddenTracks, p.Track) {
				tracks[p.Track] = struct{}{}
			}
		}
		if len(tracks) >= 5 {
			f.DeepDives = append(f.DeepDives, DeepDive{Release: r.ID, Tracks: int64(len(tracks))})
		}
	}
	heard := func(release int64) int {
		return slices.IndexFunc(plays, func(p Play) bool { return p.Release == release })
	}
	slices.SortFunc(f.DeepDives, func(a, b DeepDive) int {
		return cmp.Or(cmp.Compare(b.Tracks, a.Tracks), cmp.Compare(heard(a.Release), heard(b.Release)))
	})
	f.DeepDives = f.DeepDives[:min(5, len(f.DeepDives))]

	for i, start := 0, 0; i < len(plays); i++ {
		if i > 0 && plays[i].At-plays[i-1].At >= 1800 {
			start = i
		}
		if i+1 < len(plays) && plays[i+1].At-plays[i].At < 1800 {
			continue // not over yet
		}
		if secs := plays[i].At - plays[start].At + min(plays[i].DurationMS/1000, 1800); f.Session.Plays == 0 || secs > f.Session.Seconds {
			f.Session = Session{Start: plays[start].At, Seconds: secs, Plays: int64(i - start + 1)}
		}
	}
	for i := range plays { // the run of each artist that ends here
		for _, a := range artistsOf(plays[i]) {
			j := i
			for j > 0 && slices.Contains(artistsOf(plays[j-1]), a) {
				j--
			}
			n := int64(i - j + 1) // of equals the artist heard first in the period
			if more := cmp.Compare(n, f.Binge.Plays); !has(cat.HiddenArtists, a) && n >= 10 && (more > 0 || more == 0 && order[a] < order[f.Binge.Artist]) {
				f.Binge = Binge{Artist: a, Plays: n, Start: plays[j].At}
			}
		}
	}
	for _, a := range chart(plays, artistsOf, cat.HiddenArtists) {
		if len(f.NewArtists) < 5 && slices.ContainsFunc(news, func(n First) bool { return n.ID == a.ID }) {
			f.NewArtists = append(f.NewArtists, a)
		}
	}
	return f
}

// Up to maxDuoArtists artists in a credit make pairs; a longer list, a compilation's, makes none, however large.
func TestDuoOfALongCredit(t *testing.T) {
	credit := func(n int64) (ids []int64) {
		for id := range n {
			ids = append(ids, id+1)
		}
		return ids
	}
	for n, want := range map[int64]Duo{32: {A: 1, B: 2, Plays: 10}, 33: {}, 3000: {}} {
		cat := Catalog{Credits: map[int64][]int64{1: credit(n)}}
		if got := facts(cat, timeframe.Week, repeat(Play{At: 1_700_000_000, Track: 1, Credit: 1}, 10), nil, nil).Duo; got != want {
			t.Errorf("%d artists: %+v, want %+v", n, got, want)
		}
	}
}

// The limit counts a credit's hidden artists too: hiding one of a compilation's doesn't make a duo of the others.
func TestDuoOfALongCreditWithAHiddenArtist(t *testing.T) {
	var all []int64
	for id := range int64(33) {
		all = append(all, id+1)
	}
	cat := Catalog{Credits: map[int64][]int64{1: all}, HiddenArtists: map[int64]struct{}{33: {}}}
	if got := facts(cat, timeframe.Week, repeat(Play{At: 1_700_000_000, Track: 1, Credit: 1}, 10), nil, nil).Duo; got != (Duo{}) {
		t.Errorf("%+v", got)
	}
}

// Of equals the one heard first in the period is on repeat, and in the biggest binge, not the one that got there first.
func TestEqualsHeardFirst(t *testing.T) {
	const monday = 1_736_121_600 // 2025-01-06
	at := func(n int, p Play) []Play {
		out := repeat(p, n)
		for i := range out {
			out[i].At = p.At + int64(i)
		}
		return out
	}
	cat := Catalog{Credits: map[int64][]int64{1: {1}, 2: {2}, 3: {3}, 4: {2, 1}}}
	plays := slices.Concat(at(1, Play{At: monday, Track: 1, Credit: 1}), at(1, Play{At: monday + 50, Track: 3, Credit: 3}),
		at(10, Play{At: monday + 100, Track: 2, Credit: 4}), at(1, Play{At: monday + 200, Track: 3, Credit: 3}), at(9, Play{At: monday + 300, Track: 1, Credit: 1}))
	got := facts(cat, timeframe.Month, plays, nil, nil)
	if want := (Repeat{Track: 1, Plays: 10, Week: 20_094, First: monday}); got.Repeat != want {
		t.Errorf("on repeat: %+v, want %+v", got.Repeat, want)
	}
	if want := (Binge{Artist: 1, Plays: 10, Start: monday + 100}); got.Binge != want {
		t.Errorf("the binge: %+v, want %+v", got.Binge, want)
	}
}

// One listen with an absurd length isn't the longest session; one without a length lasts no time.
func TestSessionOfOneListen(t *testing.T) {
	for ms, want := range map[int64]int64{0: 0, 90_000: 90, 86_400_000: 1800} {
		got := facts(Catalog{}, timeframe.Week, []Play{{At: 500, Track: 1, Credit: 1, DurationMS: ms}}, nil, nil).Session
		if got != (Session{Start: 500, Seconds: want, Plays: 1}) {
			t.Errorf("%d ms: %+v, want %d s", ms, got, want)
		}
	}
}

// Listens half an hour apart are two sessions; of two as long, the first is the longest.
func TestSessionsApart(t *testing.T) {
	play := func(at int64) Play { return Play{At: at, Track: 1, Credit: 1, DurationMS: 60_000} }
	for _, tc := range []struct {
		name  string
		plays []Play
		want  Session
	}{
		{"half an hour", []Play{play(0), play(1800)}, Session{Start: 0, Seconds: 60, Plays: 1}},
		{"a second less", []Play{play(0), play(1799)}, Session{Start: 0, Seconds: 1859, Plays: 2}},
		{"a long track is skipped", []Play{{At: 0, Track: 1, Credit: 1, DurationMS: 1_500_000}, play(300), play(480), play(660)}, Session{Start: 0, Seconds: 720, Plays: 4}},
		{"a longer one than that", []Play{{At: 0, Track: 1, Credit: 1, DurationMS: 1_500_000}, play(300), play(9000), play(10_000)}, Session{Start: 9000, Seconds: 1060, Plays: 2}},
		{"the second is longer", []Play{play(0), play(9000), play(9100)}, Session{Start: 9000, Seconds: 160, Plays: 2}},
	} {
		if got := facts(Catalog{}, timeframe.Week, tc.plays, nil, nil).Session; got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// A rank is 1 + how many shown artists have more plays; a hidden artist and one that wasn't heard have none.
func TestStandings(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {1}, 2: {2}, 3: {3}, 4: {4}}, HiddenArtists: map[int64]struct{}{4: {}}}
	s := NewPeriodScan(cat, timeframe.Week)
	for credit, plays := range map[int64]int{1: 5, 2: 5, 3: 2, 4: 9} {
		for _, p := range repeat(Play{At: 0, Track: 1, Credit: credit}, plays) {
			p.At = 0
			s.Add(p)
		}
	}
	want := []Standing{{ID: 3, Plays: 2, Rank: 3}, {ID: 1, Plays: 5, Rank: 1}, {ID: 2, Plays: 5, Rank: 1}, {ID: 4}, {ID: 9}}
	if got := s.Standings([]int64{3, 1, 2, 4, 9}); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// The first of the asked ones by rank, equals in the order they were first heard.
func TestLeading(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {1}, 2: {2}, 3: {3}, 4: {4}, 5: {5}}, HiddenArtists: map[int64]struct{}{4: {}}}
	s := NewPeriodScan(cat, timeframe.Week)
	for _, c := range []Ranked{{3, 2}, {5, 2}, {2, 2}, {4, 9}, {1, 3}} {
		for _, p := range repeat(Play{Track: 1, Credit: c.ID}, int(c.Plays)) {
			p.At = 0
			s.Add(p)
		}
	}
	want := []Standing{{ID: 1, Plays: 3, Rank: 1}, {ID: 3, Plays: 2, Rank: 2}, {ID: 2, Plays: 2, Rank: 2}}
	for n, want := range map[int][]Standing{0: nil, 2: want[:2], 3: want, 9: want} {
		if got := s.Leading([]int64{1, 2, 3, 4, 9}, n); !slices.Equal(got, want) {
			t.Errorf("%d: %v, want %v", n, got, want)
		}
	}
}

// Every artist can be asked for: the time doesn't grow with the square of how many there are.
func TestStandingsOfMany(t *testing.T) {
	const n = 200_000
	cat, ids := Catalog{Credits: map[int64][]int64{}}, []int64{}
	for id := range int64(n) {
		cat.Credits[id+1] = []int64{id + 1}
		ids = append(ids, id+1)
	}
	s := NewPeriodScan(cat, timeframe.Week)
	for _, id := range ids {
		s.Add(Play{Track: 1, Credit: id})
	}
	start := time.Now()
	if got := s.Standings(ids); got[n-1] != (Standing{ID: n, Plays: 1, Rank: 1}) {
		t.Errorf("%+v", got[n-1])
	}
	if took := time.Since(start); took > 20*time.Second { // minutes with the square
		t.Errorf("took %s", took)
	}
}

// Many credits have many more pairs than artists, so the pairs are never all in memory: an import that is made for it could take
// all of it otherwise.
func TestDuoOfManyPairs(t *testing.T) {
	const credits, artists = 8000, 20_000
	r := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // reproducible test data, not secrets
	cat := Catalog{Credits: map[int64][]int64{}}
	scan := NewPeriodScan(cat, timeframe.Week)
	for id := range int64(credits) {
		for len(cat.Credits[id]) < maxDuoArtists {
			if a := r.Int64N(artists); !slices.Contains(cat.Credits[id], a) {
				cat.Credits[id] = append(cat.Credits[id], a)
			}
		}
		if id%100 == 0 { // the duo, in 80 of them
			cat.Credits[id] = append([]int64{artists, artists + 1}, cat.Credits[id][2:]...)
		}
		scan.Add(Play{At: 1_700_000_000 + id, Track: 1, Credit: id})
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	facts, err := scan.Result(t.Context(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := facts.Duo
	runtime.ReadMemStats(&after)
	if got != (Duo{A: artists, B: artists + 1, Plays: credits / 100}) {
		t.Errorf("the duo is %+v", got)
	}
	if mib := (after.TotalAlloc - before.TotalAlloc) >> 20; mib > 32 {
		t.Errorf("%d million pairs took %d MiB", credits*maxDuoArtists*(maxDuoArtists-1)/2/1_000_000, mib)
	}
}

// An artist credited with very many others costs what its own pairs cost, not that again for every artist after it.
func TestDuoOfAnArtistWithManyPartners(t *testing.T) {
	const credits = 200_000 / (maxDuoArtists - 1)
	cat := Catalog{Credits: map[int64][]int64{}}
	scan := NewPeriodScan(cat, timeframe.Week)
	for id := range int64(credits) {
		cat.Credits[id] = []int64{1}
		for i := range int64(maxDuoArtists - 1) {
			cat.Credits[id] = append(cat.Credits[id], 2+id*(maxDuoArtists-1)+i)
		}
		for i := range int64(duoPlays) {
			scan.Add(Play{At: 1_700_000_000 + id*duoPlays + i, Track: 1, Credit: id})
		}
	}
	start := time.Now()
	f, err := scan.Result(t.Context(), nil, nil)
	if err != nil || f.Duo != (Duo{A: 1, B: 2, Plays: duoPlays}) {
		t.Errorf("%+v, %v", f, err)
	}
	if took := time.Since(start); took > 8*time.Second { // 12 s without the race detector when each artist paid for the largest
		t.Errorf("took %s", took)
	}
}

// Nobody waits for the result any more: the work ends too.
func TestResultEndsWithItsContext(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {1, 2}}}
	scan := NewPeriodScan(cat, timeframe.Week)
	for _, p := range repeat(Play{Track: 1, Credit: 1}, duoPlays) {
		scan.Add(p)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if f, err := scan.Result(ctx, nil, nil); f != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("%+v, %v", f, err)
	}
}

// Of two pairs with as many plays, the one heard first wins, whichever of its credits that was in.
func TestDuoHeardFirst(t *testing.T) {
	cat := Catalog{Credits: map[int64][]int64{1: {1, 2}, 2: {3, 4}, 3: {2, 1}}}
	var plays []Play
	for i, credit := range []int64{1, 2, 3} {
		plays = append(plays, repeat(Play{At: int64(i) * 6000, Track: 1, Credit: credit}, []int{5, 10, 5}[i])...)
	}
	for range 50 { // a map's order is different each time
		if got := facts(cat, timeframe.Week, plays, nil, nil).Duo; got != (Duo{A: 1, B: 2, Plays: 10}) {
			t.Fatalf("%+v", got)
		}
	}
}
