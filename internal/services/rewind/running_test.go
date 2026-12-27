package rewind_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Guests who may open months read the running one in every date of a year's preview and of all time, and the same once it is over (ADR-0034). Its own
// Rewind stays closed until then, and what a single day held has no date.
func TestGuestsReadTheRunningMonth(t *testing.T) {
	f := newFixture(t) // 31 December 2025, a Wednesday
	f.add(f.times(10, f.play("2025-01-07 10:00", "Alpha", "Song", "LP"))...)
	f.add(f.times(1000, f.play("2025-12-30 01:00", "Beta", "Other", "EP"))...)
	f.add(f.times(5, f.play("2025-12-30 20:00", "Alpha", "Song", "LP"))...)
	month := domain.Access{
		Year: domain.KindAccess{Enabled: true}, Month: domain.KindAccess{Enabled: true}, AllTime: true, ListeningHabits: true,
	}
	weeks, none := month, month
	weeks.Week = domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}} // the running one isn't open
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
	december := domain.Of(timeframe.Month, timeframe.DayOf(f.now.Unix()))
	for _, address := range []string{"2025", "all"} {
		f.now = f.at("2025-12-31 14:00")
		for name, c := range map[string]struct {
			guests domain.Access
			want   string
		}{"months": {month, with("2025-12")}, "months and weeks": {weeks, with("2025-12")}, "months off": {none, with("")}} {
			f.guests(c.guests)
			if got := dates(address); got != c.want {
				t.Errorf("%s, %s: %s, want %s", address, name, got, c.want)
			}
			if _, err := f.svc.Period(t.Context(), december); !errors.Is(err, errs.ErrForbidden) {
				t.Errorf("%s: a guest opens %s: %v", name, december, err)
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
	}
}
