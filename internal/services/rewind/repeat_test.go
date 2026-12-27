package rewind_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func repeated(r *rewind.OnRepeat) string {
	if r == nil {
		return "none"
	}
	return fmt.Sprintf("%s %d in %s", r.Track.Name, r.Track.Plays, r.Week)
}

func TestOnRepeat(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(6, f.play("2025-02-24 10:00", "Alpha", "One (feat. Hush)", "LP"))...) // a Monday
	f.add(f.times(6, f.play("2025-03-02 10:00", "Alpha", "One (feat. Hush)", "LP"))...) // that week's Sunday
	f.add(f.times(9, f.play("2025-03-03 10:00", "Alpha", "Two", "LP"))...)
	f.add(f.times(10, f.play("2025-04-01 10:00", "Alpha", "Three", "LP"))...) // a Tuesday; its Monday is in March
	f.add(f.times(20, f.play("2025-03-04 10:00", "Hush", "Secret", "LP"))...)
	f.add(f.times(20, f.play("2025-03-05 10:00", "Gone", "Gone", "LP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	for address, want := range map[string]string{
		"2025":     "One (feat. Hush) 12 in 2025-W09",
		"all":      "One (feat. Hush) 12 in 2025-W09",
		"2025-03":  "none", // 6 of that week, 9 of the next
		"2025-04":  "Three 10 in 2025-W14",
		"2025-W14": "none", // not in a week
	} {
		if got := repeated(f.open(admin(t), address).OnRepeat); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
	months := everything
	months.SingleDays, months.Week = false, domain.KindAccess{}
	f.guests(months)
	for address, want := range map[string]string{"2025": "One 12 in 2025-02", "2025-04": "Three 10 in 2025-04"} {
		if got := repeated(f.open(t.Context(), address).OnRepeat); got != want {
			t.Errorf("a guest with months, %s: %s, want %s", address, got, want)
		}
	}
	f.guests(domain.Access{Year: domain.KindAccess{Enabled: true}})
	if got, want := repeated(f.open(t.Context(), "2025").OnRepeat), "One 12 in "; got != want {
		t.Errorf("a guest with the year: %s, want %s", got, want)
	}
}

// The month of a week that lies in two is one in which the track was heard, on the year's page as on the month's.
func TestOnRepeatInTheMonthItWasHeard(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-01-01 10:00", "Alpha", "One", "LP"))
	f.add(f.times(10, f.play("2025-04-01 10:00", "Alpha", "Two", "LP"))...) // a Tuesday; its Monday is in March
	months := everything
	months.SingleDays, months.Week = false, domain.KindAccess{}
	f.guests(months)
	for _, address := range []string{"2025", "2025-04", "all"} {
		if got, want := repeated(f.open(t.Context(), address).OnRepeat), "Two 10 in 2025-04"; got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}

// What the settings say that guests get of "On repeat" is what the guest's Rewind has: never less than they read, nor more. Weeks within the reach,
// before it and still running, on every kind of period the card is on.
func TestOnRepeatAsTheSettingsSayIt(t *testing.T) {
	f := newFixture(t) // on Wednesday, 31 December 2025: the newest week that is over is W52
	f.add(f.times(12, f.play("2025-03-05 10:00", "Alpha", "One", "LP"))...)
	f.add(f.times(14, f.play("2025-11-26 10:00", "Alpha", "Two", "LP"))...)
	saved := func() map[timeframe.Kind]domain.Part {
		t.Helper()
		s, err := settings.NewService(f.store).Read(admin(t))
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(s.RewindCards, func(c settings.RewindCard) bool { return c.Card == domain.CardOnRepeat })
		out := map[timeframe.Kind]domain.Part{}
		for _, p := range s.RewindCards[i].Periods {
			if p.Gate.Closed != "" {
				t.Fatalf("%s is closed: %s", p.Kind, p.Gate.Closed)
			}
			out[p.Kind] = p.Gate.Missing
		}
		return out
	}
	weeks := map[string]domain.KindAccess{
		"off": {}, "4 back": {Enabled: true, Reach: domain.Reach{Previous: 4}}, "every": {Enabled: true, Reach: domain.Reach{All: true}},
	}
	got := map[string]int{} // how often a guest read the week, by the status: that none is proved of what never came
	check := func(address string) {
		t.Helper()
		p, err := domain.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		full := f.open(admin(t), address).OnRepeat.Week.String()
		week, err := domain.Parse(full)
		if err != nil {
			t.Fatal(err)
		}
		for name, access := range weeks {
			for _, days := range []bool{false, true} {
				guests := everything
				guests.Week, guests.SingleDays = access, days
				f.guests(guests)
				status := saved()[p.Kind]
				read := f.open(t.Context(), address).OnRepeat.Week.String()
				_, err := f.svc.Period(t.Context(), week)
				if err != nil && !errors.Is(err, errs.ErrForbidden) {
					t.Fatal(err)
				}
				var says bool // that this guest reads the week
				switch status {
				case "":
					says = true
				case domain.ClosedWeeks:
					says = err == nil || week.Contains(timeframe.DayOf(f.now.Unix())) // only if they may open it, or if it is still running
				case domain.ExactDates:
				default:
					t.Fatalf("weeks %s, single days %t: %q", name, days, status)
				}
				if (read == full) != says {
					t.Errorf("%s, weeks %s, single days %t: a guest reads %q of %s, the settings say %q", address, name, days, read, full, status)
				}
				if read == full {
					got[string(status)]++
				}
			}
		}
	}
	for _, address := range []string{"2025-03", "2025-11", "2025", "all"} {
		check(address)
	}
	f.add(f.times(30, f.play("2025-12-30 10:00", "Alpha", "Three", "LP"))...) // in the week that is still running
	if w := f.open(admin(t), "2025").OnRepeat.Week.String(); w != "2026-W01" {
		t.Fatalf("the week is %s, not the running one: the test proves nothing of it", w)
	}
	before := got[string(domain.ClosedWeeks)]
	check("2025")
	check("all")
	if n := got[string(domain.ClosedWeeks)] - before; n != 4 { // both pages, weeks 4 back and every one
		t.Errorf("guests read the running week %d times, want 4", n)
	}
	if got[""] == 0 || got[string(domain.ClosedWeeks)] == 0 {
		t.Errorf("no guest read a week: %v", got)
	}
}
