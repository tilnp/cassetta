package timeframe_test

import (
	"math"
	"testing"
	"time"

	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

func zone(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := domaintime.LoadZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func mustRange(t *testing.T, kind, anchor, from, to string, now time.Time, loc *time.Location) timeframe.Range {
	t.Helper()
	s, err := timeframe.Parse(timeframe.Kind(kind), anchor, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s.Range(now, loc)
}

// days checks a range's first and last local day and that it spans exactly those days of local_ts.
func days(t *testing.T, r timeframe.Range, first, last string) {
	t.Helper()
	if r.All {
		t.Fatalf("%+v is all time", r)
	}
	if got := timeframe.Date(r.First); got != first {
		t.Errorf("first day %s, want %s", got, first)
	}
	if got := timeframe.Date(r.Last); got != last {
		t.Errorf("last day %s, want %s", got, last)
	}
	if r.Start != r.First*timeframe.SecondsPerDay || r.End != (r.Last+1)*timeframe.SecondsPerDay {
		t.Errorf("[%d, %d) isn't the days %d..%d", r.Start, r.End, r.First, r.Last)
	}
}

var noon = time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

func TestRangeAnchors(t *testing.T) {
	utc := time.UTC
	for _, c := range []struct{ kind, anchor, first, last string }{
		{"day", "2025-03-14", "2025-03-14", "2025-03-14"},
		{"week", "2025-W09", "2025-02-24", "2025-03-02"},
		{"week", "2026-W53", "2026-12-28", "2027-01-03"}, // ISO week 53
		{"week", "2025-W01", "2024-12-30", "2025-01-05"}, // week 1 starts in the year before
		{"week", "2027-W01", "2027-01-04", "2027-01-10"},
		{"month", "2024-02", "2024-02-01", "2024-02-29"},
		{"month", "2025-12", "2025-12-01", "2025-12-31"},
		{"year", "2025", "2025-01-01", "2025-12-31"},
		{"year", "0001", "0001-01-01", "0001-12-31"},
		{"year", "9999", "9999-01-01", "9999-12-31"},
	} {
		r := mustRange(t, c.kind, c.anchor, "", "", noon, utc)
		if r.Kind != timeframe.Kind(c.kind) {
			t.Errorf("%s %s: kind %s", c.kind, c.anchor, r.Kind)
		}
		days(t, r, c.first, c.last)
	}
	days(t, mustRange(t, "custom", "", "2025-01-30", "2025-03-02", noon, utc), "2025-01-30", "2025-03-02")
}

// Anchors don't depend on the clock or the zone: they name local days.
func TestRangeAnchorIgnoresTheClock(t *testing.T) {
	a := mustRange(t, "month", "2025-03", "", "", noon, time.UTC)
	b := mustRange(t, "month", "2025-03", "", "", noon.AddDate(3, 0, 0), zone(t, "Asia/Kathmandu"))
	if a != b {
		t.Fatalf("%+v != %+v", a, b)
	}
}

// Rolling presets end with today in the configured zone, today included.
func TestRangePresets(t *testing.T) {
	kathmandu := zone(t, "Asia/Kathmandu")                     // +5:45
	justAfter := time.Date(2025, 6, 1, 18, 20, 0, 0, time.UTC) // 2025-06-02 00:05 in Kathmandu
	days(t, mustRange(t, "last-7-days", "", "", "", justAfter, kathmandu), "2025-05-27", "2025-06-02")
	days(t, mustRange(t, "last-30-days", "", "", "", justAfter, kathmandu), "2025-05-04", "2025-06-02")
	days(t, mustRange(t, "last-365-days", "", "", "", justAfter, kathmandu), "2024-06-03", "2025-06-02")
	// Ten minutes earlier it is still 2025-06-01 there.
	days(t, mustRange(t, "last-7-days", "", "", "", justAfter.Add(-10*time.Minute), kathmandu), "2025-05-26", "2025-06-01")
	// In UTC that instant is 2025-06-01.
	days(t, mustRange(t, "last-7-days", "", "", "", justAfter, time.UTC), "2025-05-26", "2025-06-01")
	if got := timeframe.Date(timeframe.Today(justAfter, kathmandu)); got != "2025-06-02" {
		t.Errorf("Today = %s", got)
	}
}

func TestRangeAllTime(t *testing.T) {
	r := mustRange(t, "all-time", "", "", "", noon, time.UTC)
	if !r.All || r.Start != math.MinInt64 || r.End != math.MaxInt64 || r.Kind != timeframe.AllTime {
		t.Fatalf("all time = %+v", r)
	}
	if !r.Contains(timeframe.Today(noon, time.UTC)) || !r.Contains(-1) {
		t.Fatal("all time doesn't contain every day")
	}
}

func TestRangeContains(t *testing.T) {
	r := mustRange(t, "month", "2025-03", "", "", noon, time.UTC)
	for day, want := range map[string]bool{"2025-02-28": false, "2025-03-01": true, "2025-03-31": true, "2025-04-01": false} {
		s, _ := timeframe.Parse(timeframe.Day, day, "", "")
		if got := r.Contains(s.Range(noon, time.UTC).First); got != want {
			t.Errorf("contains %s = %v", day, got)
		}
	}
}

// A DST day is one local day, 86,400 s of local_ts, holding its 23 or 25 real hours of listens and nothing else.
func TestRangeDSTDay(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	for _, c := range []struct {
		day   string
		hours int
	}{{"2025-03-30", 23}, {"2025-10-26", 25}} {
		r := mustRange(t, "day", c.day, "", "", noon, lj)
		days(t, r, c.day, c.day)
		start, _ := time.ParseInLocation(time.DateOnly, c.day, lj)
		end := start.AddDate(0, 0, 1)
		if got := end.Sub(start); got != time.Duration(c.hours)*time.Hour {
			t.Fatalf("%s lasts %s", c.day, got)
		}
		in := func(i time.Time) bool {
			ts := domaintime.LocalTS(i.Unix(), lj)
			return r.Start <= ts && ts < r.End
		}
		for i := start; i.Before(end); i = i.Add(time.Minute) {
			if !in(i) {
				t.Fatalf("%s: %s is outside its day", c.day, i.UTC())
			}
		}
		if in(start.Add(-time.Second)) || in(end) {
			t.Fatalf("%s: an instant of another day is inside", c.day)
		}
	}
}

// New Year in the zone: the last second of the year is in it, local midnight is in the next.
func TestRangeNewYear(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	r := mustRange(t, "year", "2025", "", "", noon, lj)
	last := time.Date(2025, 12, 31, 23, 59, 59, 0, lj)
	if ts := domaintime.LocalTS(last.Unix(), lj); ts < r.Start || ts >= r.End {
		t.Fatal("the year's last second is outside it")
	}
	if ts := domaintime.LocalTS(last.Add(time.Second).Unix(), lj); ts < r.End {
		t.Fatal("next year's first second is inside")
	}
}

// DayOf floors: local_ts is negative for a listen in 1970-01-01's first hours west of UTC.
func TestDayOfFloors(t *testing.T) {
	for ts, want := range map[int64]int64{
		0: 0, 1: 0, 86_399: 0, 86_400: 1, -1: -1, -86_400: -1, -86_401: -2,
	} {
		if got := timeframe.DayOf(ts); got != want {
			t.Errorf("DayOf(%d) = %d, want %d", ts, got, want)
		}
	}
	ny := zone(t, "America/New_York")
	if got := timeframe.Date(timeframe.DayOf(domaintime.LocalTS(3600, ny))); got != "1969-12-31" {
		t.Errorf("1970-01-01T01:00Z in New York is local day %s", got)
	}
}

// The last 24 hours are the last 86,400 s of local_ts up to now, its first day the one it starts in, its last today
// (ADR-0014 amendment 2026-12-14); on a DST night that is 23 or 25 real hours, like a DST day.
func TestRangeLast24Hours(t *testing.T) {
	kathmandu := zone(t, "Asia/Kathmandu")                     // +5:45
	justAfter := time.Date(2025, 6, 1, 18, 20, 0, 0, time.UTC) // 2025-06-02 00:05 in Kathmandu
	r := mustRange(t, "last-24-hours", "", "", "", justAfter, kathmandu)
	now := domaintime.LocalTS(justAfter.Unix(), kathmandu)
	if r.All || r.Kind != timeframe.Last24Hours || r.Start != now-timeframe.SecondsPerDay || r.End != now+1 {
		t.Fatalf("last 24 hours = %+v, local now %d", r, now)
	}
	if first, last := timeframe.Date(r.First), timeframe.Date(r.Last); first != "2025-06-01" || last != "2025-06-02" {
		t.Errorf("days %s..%s, want 2025-06-01..2025-06-02", first, last)
	}
	// At local midnight exactly it starts at the previous midnight: one day.
	midnight := time.Date(2025, 6, 2, 0, 0, 0, 0, kathmandu)
	r = mustRange(t, "last-24-hours", "", "", "", midnight, kathmandu)
	if first, last := timeframe.Date(r.First), timeframe.Date(r.Last); first != "2025-06-01" || last != "2025-06-02" {
		t.Errorf("at midnight: days %s..%s", first, last)
	}

	lj := zone(t, "Europe/Ljubljana")
	for _, c := range []struct {
		now   time.Time
		hours int
	}{
		{time.Date(2025, 3, 30, 12, 0, 0, 0, lj), 23},  // spring forward at 02:00 that night
		{time.Date(2025, 10, 26, 12, 0, 0, 0, lj), 25}, // fall back at 03:00
	} {
		r := mustRange(t, "last-24-hours", "", "", "", c.now, lj)
		in := func(i time.Time) bool {
			ts := domaintime.LocalTS(i.Unix(), lj)
			return r.Start <= ts && ts < r.End
		}
		from := c.now.Add(-time.Duration(c.hours) * time.Hour)
		for i := from; !i.After(c.now); i = i.Add(time.Minute) {
			if !in(i) {
				t.Fatalf("%s: %s is outside", c.now, i.UTC())
			}
		}
		if in(from.Add(-time.Second)) || in(c.now.Add(time.Second)) {
			t.Fatalf("%s: an instant outside the window is inside", c.now)
		}
	}
}
