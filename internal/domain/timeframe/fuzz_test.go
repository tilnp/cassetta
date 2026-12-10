package timeframe_test

import (
	"errors"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// FuzzTimeframe feeds any parameters and clock to Parse and Range (ADR-0023): never a panic; a refusal is a 400;
// every accepted timeframe is a non-empty range whose days lie inside it.
func FuzzTimeframe(f *testing.F) {
	for _, s := range [][4]string{
		{"day", "2025-03-14", "", ""},
		{"week", "2026-W53", "", ""},
		{"week", "9999-W52", "", ""},
		{"month", "9999-12", "", ""},
		{"year", "0001", "", ""},
		{"custom", "", "0001-01-01", "9999-12-31"},
		{"custom", "", "2025-03-01", "2025-02-28"},
		{"last-365-days", "", "", ""},
		{"all-time", "", "", ""},
		{"day", "2025-02-29", "", ""},
		{"week", "2025-W\xff9", "", ""},
		{"", "", "", ""},
	} {
		f.Add(s[0], s[1], s[2], s[3], int64(1_750_000_000), "Asia/Kathmandu")
	}
	f.Add("last-7-days", "", "", "", int64(0), "America/New_York")
	zones := map[string]*time.Location{}
	for _, name := range []string{"UTC", "Asia/Kathmandu", "America/New_York", "Pacific/Kiritimati", "Etc/GMT+12"} {
		zones[name] = zone(f, name)
	}
	f.Fuzz(func(t *testing.T, kind, anchor, from, to string, now int64, zoneName string) {
		s, err := timeframe.Parse(timeframe.Kind(kind), anchor, from, to)
		if err != nil {
			var ve *errs.ValidationError
			if !errors.As(err, &ve) || len(ve.Fields) == 0 {
				t.Fatalf("refused with %v, want a 400 naming a field", err)
			}
			return
		}
		loc := zones[zoneName]
		if loc == nil {
			loc = time.UTC
		}
		// The clock is a listened_at: from 1970 to the end of 9999 (ADR-0006).
		now = max(now, 0) % listen.MaxListenedAt
		r := s.Range(time.Unix(now, 0), loc)
		if r.Start >= r.End {
			t.Fatalf("%+v is empty", r)
		}
		if r.Kind != s.Kind {
			t.Fatalf("kind %s, want %s", r.Kind, s.Kind)
		}
		if !r.All && (r.First > r.Last || r.Start != r.First*timeframe.SecondsPerDay ||
			r.End != (r.Last+1)*timeframe.SecondsPerDay) {
			t.Fatalf("%+v: days and range disagree", r)
		}
	})
}
