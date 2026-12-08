package lbsync

import (
	"slices"
	"testing"
	"time"

	domaintime "github.com/tilnp/cassetta/internal/domain/time"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := domaintime.LoadZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// runsBetween lists the scheduled runs after from up to to, as local times with their offsets.
func runsBetween(from, to time.Time, loc *time.Location, interval int) []string {
	var out []string
	for t := NextRun(from, loc, interval); !t.After(to); t = NextRun(t, loc, interval) {
		out = append(out, t.In(loc).Format("01-02 15:04 -07"))
	}
	return out
}

// ADR-0017: runs at local midnight + k × interval, strictly after now.
func TestNextRunEachInterval(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	now := time.Date(2026, 6, 10, 10, 30, 0, 0, lj)
	for interval, want := range map[int]string{
		1: "06-10 11:00", 2: "06-10 12:00", 3: "06-10 12:00", 4: "06-10 12:00", 6: "06-10 12:00", 8: "06-10 16:00",
		12: "06-10 12:00", 24: "06-11 00:00",
	} {
		if got := NextRun(now, lj, interval).In(lj).Format("01-02 15:04"); got != want {
			t.Errorf("every %d h: %s, want %s", interval, got, want)
		}
	}
	at := time.Date(2026, 6, 10, 12, 0, 0, 0, lj)
	if got := NextRun(at, lj, 6).In(lj).Format("15:04"); got != "18:00" {
		t.Errorf("at a run time: %s, want the next one", got)
	}
	if got := NextRun(time.Date(2026, 12, 31, 23, 0, 0, 0, lj), lj, 6).In(lj).Format("2006-01-02 15:04"); got != "2027-01-01 00:00" {
		t.Errorf("New Year's Eve: %s", got)
	}
}

// The day the clocks go forward (Ljubljana, 29 March 2026, 02:00 → 03:00): 02:00 is skipped and time.Date maps it
// to 03:00, the same instant: it runs once. 23 runs in the 23-hour day.
func TestNextRunSpringForward(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	from, to := time.Date(2026, 3, 28, 23, 30, 0, 0, lj), time.Date(2026, 3, 29, 23, 30, 0, 0, lj)
	got := runsBetween(from, to, lj, 1)
	if len(got) != 23 || !slices.Equal(got[:5], []string{
		"03-29 00:00 +01", "03-29 01:00 +01", "03-29 03:00 +02", "03-29 04:00 +02", "03-29 05:00 +02",
	}) {
		t.Fatalf("hourly: %d runs %q", len(got), got)
	}
	if got := runsBetween(from, to, lj, 6); !slices.Equal(got, []string{
		"03-29 00:00 +01", "03-29 06:00 +02", "03-29 12:00 +02", "03-29 18:00 +02",
	}) {
		t.Fatalf("every 6 h: %q", got)
	}
}

// The day the clocks go back (Ljubljana, 25 October 2026, 03:00 → 02:00): 02:00 comes twice and runs once. 24 runs in
// the 25-hour day.
func TestNextRunFallBack(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	from, to := time.Date(2026, 10, 24, 23, 30, 0, 0, lj), time.Date(2026, 10, 25, 23, 30, 0, 0, lj)
	got := runsBetween(from, to, lj, 1)
	if len(got) != 24 || !slices.Equal(got[:5], []string{
		"10-25 00:00 +02", "10-25 01:00 +02", "10-25 02:00 +01", "10-25 03:00 +01", "10-25 04:00 +01",
	}) {
		t.Fatalf("hourly: %d runs %q", len(got), got)
	}
	if got := runsBetween(from, to, lj, 12); !slices.Equal(got, []string{"10-25 00:00 +02", "10-25 12:00 +01"}) {
		t.Fatalf("every 12 h: %q", got)
	}
}

// A zone whose midnight a DST change skips (Santiago, 6 September 2026: 00:00 → 01:00): time.Date maps that
// midnight to 23:00 the evening before, so the run is then, once; after it the next is the following midnight.
func TestNextRunSkippedMidnight(t *testing.T) {
	sa := zone(t, "America/Santiago")
	from, to := time.Date(2026, 9, 5, 12, 0, 0, 0, sa), time.Date(2026, 9, 7, 12, 0, 0, 0, sa)
	if got := runsBetween(from, to, sa, 24); !slices.Equal(got, []string{"09-05 23:00 -04", "09-07 00:00 -03"}) {
		t.Fatalf("daily: %q", got)
	}
	if got := runsBetween(from, to, sa, 12); !slices.Equal(got, []string{
		"09-05 23:00 -04", "09-06 12:00 -03", "09-07 00:00 -03", "09-07 12:00 -03",
	}) {
		t.Fatalf("every 12 h: %q", got)
	}
	late := time.Date(2026, 9, 5, 23, 30, 0, 0, sa) // after the mapped midnight
	if got := NextRun(late, sa, 24).In(sa).Format("01-02 15:04"); got != "09-07 00:00" {
		t.Fatalf("after the mapped midnight: %s, want the next midnight, not an instant in the past", got)
	}
}
