package stats_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// heatDays renders a heatmap as "date plays ms/1000" lines.
func heatDays(h stats.Heatmap) []string {
	out := []string{}
	for _, d := range h.Days {
		out = append(out, fmt.Sprintf("%s %d %d", timeframe.Date(d.Day), d.Plays, d.DurationMS/1000))
	}
	return out
}

func wantHeat(t *testing.T, h stats.Heatmap, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := heatDays(h); !slices.Equal(got, want) {
		t.Fatalf("heatmap = %q, want %q", got, want)
	}
}

// A fall DST day is one local day with its 25 hours: both 02:30s and the late evening count on it, once.
func TestHeatmapDSTDayCountsOnce(t *testing.T) {
	f := newFixture(t) // Europe/Ljubljana
	utc := func(s string) time.Time {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	f.add(
		f.playAt(utc("2025-10-25T21:59:00Z"), "A", "T", ""), // 23:59 CEST on the 25th
		f.playAt(utc("2025-10-25T22:30:00Z"), "A", "T", ""), // 00:30 CEST on the 26th
		f.playAt(utc("2025-10-26T00:30:00Z"), "A", "T", ""), // 02:30 CEST
		f.playAt(utc("2025-10-26T01:30:00Z"), "A", "T", ""), // 02:30 CET, the repeated hour
		f.playAt(utc("2025-10-26T22:59:00Z"), "A", "T", ""), // 23:59 CET
		f.playAt(utc("2025-10-26T23:00:00Z"), "A", "T", ""), // 00:00 on the 27th
	)
	h, err := f.svc.Heatmap(admin(t), q(timeframe.Month, "2025-10"))
	if err != nil {
		t.Fatal(err)
	}
	wantHeat(t, h, "2025-10-25 1 180", "2025-10-26 4 720", "2025-10-27 1 180")
}

// Excluded listens are left out, hidden entities' listens count (ADR-0012); only the range's days appear.
func TestHeatmapVisibilityAndRange(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2025-02-28 23:59", "A", "Before", ""),
		f.play("2025-03-01 00:00", "A", "Kept", ""),
		f.play("2025-03-01 10:00", "Hidden", "Hidden Song", ""),
		f.play("2025-03-01 11:00", "A", "Noise", ""),
		f.play("2025-03-02 11:00", "A", "Noise", ""),
		f.play("2025-03-31 23:59", "A", "Kept", ""),
		f.play("2025-04-01 00:00", "A", "After", ""),
	)
	f.hide("artists", "Hidden")
	f.exclude("Noise")
	h, err := f.svc.Heatmap(admin(t), q(timeframe.Month, "2025-03"))
	if err != nil {
		t.Fatal(err)
	}
	wantHeat(t, h, "2025-03-01 2 360", "2025-03-31 1 180")
	if all, err := f.svc.Heatmap(admin(t), allTime); err != nil || len(all.Days) != 4 {
		t.Fatalf("all time: %q, %v", heatDays(all), err)
	}
}

// local_ts is negative for a listen in 1970-01-01's first hours west of UTC: its day floors to 1969-12-31.
func TestHeatmapFloorsNegativeLocalTS(t *testing.T) {
	f := newFixtureIn(t, "America/New_York", true)
	f.add(
		f.playAt(time.Unix(3600, 0), "A", "T", ""),      // 1969-12-31 20:00 local
		f.playAt(time.Unix(6*3600, 0), "A", "T", ""),    // 1970-01-01 01:00 local
		f.playAt(time.Unix(4*3600+59, 0), "A", "T", ""), // 1969-12-31 23:00:59 local
	)
	h, err := f.svc.Heatmap(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantHeat(t, h, "1969-12-31 2 360", "1970-01-01 1 180")
}

// The heatmap walks only the days that have listens: years apart cost nothing, and a day whose every listen is
// excluded is passed over, not shown empty.
func TestHeatmapSkipsGapsAndExcludedDays(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("1971-05-04 08:00", "A", "Early", ""),
		f.play("2025-03-01 10:00", "A", "Noise", ""),
		f.play("2025-03-01 11:00", "A", "Noise", ""),
		f.play("9998-12-30 23:00", "A", "Late", ""),
		f.play("9998-12-30 23:30", "A", "Late", ""),
	)
	f.exclude("Noise")
	h, err := f.svc.Heatmap(admin(t), allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantHeat(t, h, "1971-05-04 1 180", "9998-12-30 2 360")
}

// The day walk agrees with a reference GROUP BY on the floored day over random listens: clustered so days repeat,
// some excluded, around 1970 west of UTC, for all time and one year.
func TestHeatmapMatchesReference(t *testing.T) {
	f := newFixtureIn(t, "America/New_York", true)
	rnd := rand.New(rand.NewPCG(7, 13)) //nolint:gosec // a fixed seed: reproducible test data, not secrets
	var ls []listen.Raw
	excluded := map[int]bool{}
	for i := range 400 {
		day := rnd.Int64N(60) * 9 // a few hundred days over about 1.5 years, several listens on most
		at := time.Unix(day*86400+rnd.Int64N(86400), 0).UTC()
		title := "T"
		if rnd.IntN(5) == 0 {
			title, excluded[i] = "Noise", true
		}
		ls = append(ls, f.playAt(at, "A", title, ""))
	}
	f.add(ls...)
	f.exclude("Noise")
	reference := func(year int) []string {
		plays := map[int64]int64{}
		for i, l := range ls {
			sec, _ := l.ListenedAt.Int64()
			_, off := time.Unix(sec, 0).In(f.loc).Zone()
			local := sec + int64(off)
			if excluded[i] || (year != 0 && time.Unix(local, 0).UTC().Year() != year) {
				continue
			}
			plays[timeframe.DayOf(local)]++
		}
		out := []string{}
		for _, d := range slices.Sorted(maps.Keys(plays)) {
			out = append(out, fmt.Sprintf("%s %d %d", timeframe.Date(d), plays[d], plays[d]*180))
		}
		return out
	}
	for year, query := range map[int]stats.Query{0: allTime, 1970: q(timeframe.Year, "1970")} {
		h, err := f.svc.Heatmap(admin(t), query)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := heatDays(h), reference(year); !slices.Equal(got, want) {
			t.Errorf("year %d: heatmap = %q, want %q", year, got, want)
		}
	}
}

func TestHeatmapBeforeSetup(t *testing.T) {
	f := newFixtureIn(t, "UTC", false)
	h, err := f.svc.Heatmap(admin(t), allTime)
	if err != nil || h.Days == nil || len(h.Days) != 0 {
		t.Fatalf("%+v, %v", h, err)
	}
}
