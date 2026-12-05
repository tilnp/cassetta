package time_test

import (
	"testing"
	"time"
	_ "time/tzdata" // hermetic: the zones below don't depend on the machine's zoneinfo

	dtime "github.com/tilnp/cassetta/internal/domain/time"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func utc(y int, mo time.Month, d, h, mi, s int) int64 {
	return time.Date(y, mo, d, h, mi, s, 0, time.UTC).Unix()
}

func TestLocalTS(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	ktm := zone(t, "Asia/Kathmandu")
	cases := []struct {
		name string
		at   int64 // UTC listened_at
		loc  *time.Location
		want int64 // the local wall clock, written as if it were UTC
	}{
		{"winter, +1", utc(2026, 1, 15, 12, 0, 0), lj, utc(2026, 1, 15, 13, 0, 0)},
		{"spring: last second before the change", utc(2026, 3, 29, 0, 59, 59), lj, utc(2026, 3, 29, 1, 59, 59)},
		{"spring: first second after the change", utc(2026, 3, 29, 1, 0, 0), lj, utc(2026, 3, 29, 3, 0, 0)},
		{"fall: the repeated hour, first pass (+2)", utc(2026, 10, 25, 0, 30, 0), lj, utc(2026, 10, 25, 2, 30, 0)},
		{"fall: the repeated hour, second pass (+1)", utc(2026, 10, 25, 1, 30, 0), lj, utc(2026, 10, 25, 2, 30, 0)},
		{"fall: after the change", utc(2026, 10, 25, 2, 0, 0), lj, utc(2026, 10, 25, 3, 0, 0)},
		{"new year in +1", utc(2025, 12, 31, 23, 30, 0), lj, utc(2026, 1, 1, 0, 30, 0)},
		{"+5:45", utc(2026, 6, 1, 18, 15, 0), ktm, utc(2026, 6, 2, 0, 0, 0)},
		{"utc", utc(2026, 6, 1, 18, 15, 0), time.UTC, utc(2026, 6, 1, 18, 15, 0)},
		{"nil location is UTC", utc(2026, 6, 1, 18, 15, 0), nil, utc(2026, 6, 1, 18, 15, 0)},
		{"before 1970", utc(1969, 7, 20, 20, 17, 0), lj, utc(1969, 7, 20, 21, 17, 0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := dtime.LocalTS(c.at, c.loc); got != c.want {
				t.Errorf("LocalTS = %s, want %s", time.Unix(got, 0).UTC(), time.Unix(c.want, 0).UTC())
			}
		})
	}
}

// TestLocalTSISOWeek53: 2026 has 53 ISO weeks (Dec 31 is a Thursday). Weeks come from local_ts by plain UTC
// arithmetic, so a listen on local Monday Dec 28 00:30 (still Sunday in UTC) is in 2026-W53.
func TestLocalTSISOWeek53(t *testing.T) {
	lj := zone(t, "Europe/Ljubljana")
	cases := []struct {
		at         int64
		year, week int
	}{
		{utc(2026, 12, 27, 22, 30, 0), 2026, 52}, // local Sun Dec 27 23:30
		{utc(2026, 12, 27, 23, 30, 0), 2026, 53}, // local Mon Dec 28 00:30
		{utc(2027, 1, 3, 22, 30, 0), 2026, 53},   // local Sun Jan 3 23:30
		{utc(2027, 1, 3, 23, 30, 0), 2027, 1},    // local Mon Jan 4 00:30
	}
	for _, c := range cases {
		y, w := time.Unix(dtime.LocalTS(c.at, lj), 0).UTC().ISOWeek()
		if y != c.year || w != c.week {
			t.Errorf("listen at %s: ISO week %d-W%02d, want %d-W%02d", time.Unix(c.at, 0).UTC(), y, w, c.year, c.week)
		}
	}
}
