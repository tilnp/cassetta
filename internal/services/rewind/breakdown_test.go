package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

// bars are a breakdown's parts with listens, and how many parts there are.
func bars(b *rewind.Breakdown) string {
	if b == nil {
		return "none"
	}
	var out []string
	for _, bar := range b.Bars {
		if bar.Plays == 0 {
			continue
		}
		s := fmt.Sprintf("%s %d", bar.Of, bar.Plays)
		if bar.DurationMS != bar.Plays*180_000 {
			s += fmt.Sprintf(" (%d ms)", bar.DurationMS)
		}
		if bar.Track != nil {
			s += fmt.Sprintf(" %s %d", bar.Track.Name, bar.Track.Plays)
		}
		out = append(out, s)
	}
	return fmt.Sprintf("%d %ss: %s", len(b.Bars), b.By, strings.Join(out, ", "))
}

func TestBreakdown(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2022-12-31 23:59", "Alpha", "One", "LP"))
	f.add(f.times(2, f.play("2025-01-31 10:00", "Alpha", "One", "LP"))...)
	f.add(f.times(3, f.play("2025-03-03 10:00", "Alpha", "Two (feat. Hush)", "LP"))...)
	f.add(f.times(4, f.play("2025-03-09 10:00", "Hush", "Secret", "LP"))...)
	f.add(f.times(2, f.play("2025-04-09 10:00", "Hush", "Secret", "LP"))...)
	f.add(f.times(5, f.play("2025-03-04 10:00", "Gone", "Gone", "LP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)
	for address, want := range map[string]string{
		"2025-W10": "7 days: 2025-03-03 3, 2025-03-09 4",
		"2025-03":  "31 days: 2025-03-03 3, 2025-03-09 4",
		"2025-06":  "none",
		// Up to June, the current month; April had only a hidden artist's track.
		"2025": "6 months: 2025-01 2 One 2, 2025-03 7 Two (feat. Hush) 3, 2025-04 2",
		"all":  "4 years: 2022 1, 2025 11",
	} {
		if got := bars(f.open(admin(t), address).Breakdown); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
		want = strings.Replace(want, " (feat. Hush)", "", 1)
		if got := bars(f.open(t.Context(), address).Breakdown); got != want {
			t.Errorf("a guest, %s: %s, want %s", address, got, want)
		}
	}
}

// Day bars need "Single days"; month and year bars that guests may open the kind at all, however far back.
func TestBreakdownForGuests(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-31 10:00", "Alpha", "One", "LP"), f.play("2025-03-03 10:00", "Alpha", "One", "LP"))
	for _, tc := range []struct {
		what  string
		close func(*domain.Access)
		shown string
	}{
		{"everything open", func(*domain.Access) {}, "week month year all"},
		{"no single days", func(a *domain.Access) { a.SingleDays = false }, "year all"},
		{"the current month only", func(a *domain.Access) { a.Month.Reach = domain.Reach{} }, "week year all"},
		{"no months", func(a *domain.Access) { a.Month.Enabled = false }, "week all"},
		{"no years", func(a *domain.Access) { a.Year.Enabled = false }, "week month"},
	} {
		a := everything
		tc.close(&a)
		f.guests(a)
		var shown []string
		for _, p := range [][2]string{{"week", "2025-W10"}, {"month", "2025-03"}, {"year", "2025"}, {"all", "all"}} {
			period, _ := domain.Parse(p[1])
			if r, err := f.svc.Period(t.Context(), period); err == nil && r.Breakdown != nil {
				shown = append(shown, p[0])
			}
		}
		if got := strings.Join(shown, " "); got != tc.shown {
			t.Errorf("%s: %q, want %q", tc.what, got, tc.shown)
		}
	}
}
