package rewind_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Guests read the running week in every date of a year's preview and of all time where weeks are open to them, else the running month where months are, and the
// same once it is over (ADR-0034). Its own Rewind stays closed until then, and what a single day held has no date.
func TestGuestsReadTheRunningPeriod(t *testing.T) {
	f := newFixture(t) // 31 December 2025, a Wednesday
	f.add(f.times(10, f.play("2025-01-07 10:00", "Alpha", "Song", "LP"))...)
	f.add(f.times(1000, f.play("2025-12-30 01:00", "Beta", "Other", "EP"))...)
	f.add(f.times(5, f.play("2025-12-30 20:00", "Alpha", "Song", "LP"))...)
	month := domain.Access{
		Year: domain.KindAccess{Enabled: true}, Month: domain.KindAccess{Enabled: true}, AllTime: true, ListeningHabits: true,
	}
	both, week, none := month, month, month
	both.Week = domain.KindAccess{Enabled: true} // only the newest one that is over
	week.Week, week.Month = both.Week, domain.KindAccess{}
	none.Month = domain.KindAccess{}
	dates := func(address string) string {
		t.Helper()
		r := f.open(t.Context(), address)
		if r.TopArtists == nil || r.OnRepeat == nil || len(r.Comebacks) != 1 || r.Milestones == nil || r.Session == nil || r.Binge == nil {
			t.Fatalf("%s: a card is missing: %+v", address, r)
		}
		if s, b := r.Session.Date.String(), r.Binge.Date.String(); s != "" || b != "" {
			t.Errorf("%s: the session has the date %q, the binge %q", address, s, b)
		}
		return fmt.Sprintf("since %s, week %s, back %s, %s, %s, %s, %s", r.TopArtists.Since, r.OnRepeat.Week, r.Comebacks[0].Back, reached(r.Milestones),
			milestones(r.Reached.Artists), milestones(r.Reached.Releases), milestones(r.Reached.Tracks))
	}
	with := func(date string) string {
		return fmt.Sprintf("since %[1]s, week %[1]s, back %[1]s, 1000 plays %[1]s, Beta 1000 %[1]s, EP 1000 %[1]s, Other 1000 %[1]s", date)
	}
	today := timeframe.DayOf(f.now.Unix())
	december, running := domain.Of(timeframe.Month, today), domain.Of(timeframe.Week, today)
	for _, address := range []string{"2025", "all"} {
		f.now = f.at("2025-12-31 14:00")
		for name, c := range map[string]struct {
			guests domain.Access
			want   string
		}{
			"months": {month, with("2025-12")}, "months and weeks": {both, with("2026-W01")}, "weeks": {week, with("2026-W01")}, "neither": {none, with("")},
		} {
			f.guests(c.guests)
			if got := dates(address); got != c.want {
				t.Errorf("%s, %s: %s, want %s", address, name, got, c.want)
			}
			for _, p := range []domain.Period{december, running} {
				if _, err := f.svc.Period(t.Context(), p); !errors.Is(err, errs.ErrForbidden) {
					t.Errorf("%s: a guest opens %s: %v", name, p, err)
				}
			}
		}
		f.now = f.at("2026-01-01 14:00")
		f.guests(month)
		if got := dates(address); got != with("2025-12") {
			t.Errorf("%s, once December is over: %s", address, got)
		}
		if _, err := f.svc.Period(t.Context(), december); err != nil {
			t.Errorf("once it is over, %s: %v", december, err)
		}
		f.now = f.at("2026-01-05 14:00") // the week is over too; 2025 isn't the running year anymore
		f.guests(both)
		if got := dates(address); got != with("2026-W01") {
			t.Errorf("%s, once the week is over: %s", address, got)
		}
		if _, err := f.svc.Period(t.Context(), running); err != nil {
			t.Errorf("once it is over, %s: %v", running, err)
		}
	}
}
