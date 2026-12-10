package stats_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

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

func TestHeatmapBeforeSetup(t *testing.T) {
	f := newFixtureIn(t, "UTC", false)
	h, err := f.svc.Heatmap(admin(t), allTime)
	if err != nil || h.Days == nil || len(h.Days) != 0 {
		t.Fatalf("%+v, %v", h, err)
	}
}
