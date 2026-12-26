package rewind_test

import (
	"context"
	"fmt"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
)

func (f *fixture) periods(ctx context.Context) string {
	f.t.Helper()
	offers, err := f.svc.Periods(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, o := range offers {
		to := o.To.String()
		if o.Preview {
			to += " (preview)"
		}
		out = append(out, fmt.Sprintf("%s to %s %v", o.From, to, o.Heard))
	}
	return fmt.Sprint(out)
}

// A guest is told only of periods they may open, those with listens marked; nothing outside of them, not that there are listens.
func TestRewindPeriodsForGuests(t *testing.T) {
	f := newFixture(t)
	now := "[all to all [] 2025 to 2025 (preview) [] 2025-11 to 2025-11 [] 2025-W52 to 2025-W52 []]"
	if got := f.periods(admin(t)); got != now {
		t.Errorf("without listens: %s", got)
	}
	f.add(f.play("2020-12-31 23:00", "Gone", "Gone", "LP"), f.play("2021-01-01 10:00", "Alpha", "One", "LP"),
		f.play("2023-05-01 10:00", "Alpha", "One", "LP"), f.play("2023-05-31 10:00", "Alpha", "One", "LP"),
		f.play("2025-10-10 10:00", "Hush", "Secret", "LP"), f.play("2025-11-10 10:00", "Alpha", "One", "LP"), f.play("2025-12-27 10:00", "Alpha", "One", "LP"),
		f.play("2025-12-30 10:00", "Alpha", "One", "LP"), // in the running week and month
		f.play("2026-01-01 10:00", "Alpha", "One", "LP")) // tomorrow: not yet
	f.excludeGone()
	f.hide("artists", "Hush")
	all := "[all to all [all] 2021 to 2025 (preview) [2025 2023 2021] 2021-01 to 2025-11 [2025-11 2025-10 2023-05 2021-01] " +
		"2020-W53 to 2025-W52 [2025-W52 2025-W46 2025-W41 2023-W22 2023-W18 2020-W53]]"
	if got := f.periods(admin(t)); got != all {
		t.Errorf("the admin: %s", got)
	}
	f.guests(everything)
	if got := f.periods(t.Context()); got != all {
		t.Errorf("a guest who may open everything: %s", got)
	}
	for name, c := range map[string]struct {
		guests domain.Access
		want   string
	}{
		"nothing": {domain.Access{SingleDays: true, ListeningHabits: true}, "[]"},
		"the newest two months, the newest week": {domain.Access{
			Month: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 1}}, Week: domain.KindAccess{Enabled: true},
		}, "[2025-10 to 2025-11 [2025-11 2025-10] 2025-W52 to 2025-W52 [2025-W52]]"},
		// From 2025, as if there were nothing before 2024 either.
		"two years, nothing heard in one":       {domain.Access{Year: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 1}}}, "[2025 to 2025 (preview) [2025]]"},
		"three years, nothing heard in the 2nd": {domain.Access{Year: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 2}}}, "[2023 to 2025 (preview) [2025 2023]]"},
		"further back than the listens":         {domain.Access{Year: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 50}}}, "[2021 to 2025 (preview) [2025 2023 2021]]"},
	} {
		f.guests(c.guests)
		if got := f.periods(t.Context()); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
		// Everything offered can be opened (Period refuses the rest).
		offers, err := f.svc.Periods(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range offers {
			for _, p := range append(o.Heard, o.From, o.To) {
				if _, err := f.svc.Period(t.Context(), p); err != nil {
					t.Errorf("%s: %s is offered: %v", name, p, err)
				}
			}
		}
	}
}

// With listens only before what is open, a guest gets the answer there is without any.
func TestRewindPeriodsWithEarlierListensOnly(t *testing.T) {
	f := newFixture(t)
	f.guests(domain.Access{Year: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 2}}, Month: domain.KindAccess{Enabled: true, Reach: domain.Reach{Previous: 3}}})
	without := f.periods(t.Context())
	f.add(f.play("2021-01-01 10:00", "Alpha", "One", "LP"))
	if got := f.periods(t.Context()); got != without || got != "[2025 to 2025 (preview) [] 2025-11 to 2025-11 []]" {
		t.Errorf("%s, without any listens %s", got, without)
	}
}

// Listens in periods that aren't available yet are nowhere in the list, for the admin either.
func TestRunningPeriodsAreNotOffered(t *testing.T) {
	f := newFixture(t)
	f.now = f.at("2025-06-15 14:00")
	f.add(f.play("2025-06-14 10:00", "Alpha", "One", "LP"))
	f.guests(everything)
	for name, ctx := range map[string]context.Context{"the admin": admin(t), "a guest": t.Context()} {
		if got := f.periods(ctx); got != "[all to all [all] 2024 to 2024 [] 2025-05 to 2025-05 [] 2025-W23 to 2025-W23 []]" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestPeriodsWithoutAnAccountOrStore(t *testing.T) {
	f := newFixtureWithoutAccount(t)
	if got := f.periods(admin(t)); got != "[all to all [] 2025 to 2025 (preview) [] 2025-11 to 2025-11 [] 2025-W52 to 2025-W52 []]" {
		t.Errorf("before setup: %s", got)
	}
	f.change("DELETE FROM settings WHERE key = 'guest_rewind'")
	if _, err := f.svc.Periods(t.Context()); err == nil {
		t.Error("a guest without the setting got an answer")
	}
	_ = f.db.Close()
	if _, err := f.svc.Periods(admin(t)); err == nil {
		t.Errorf("a closed database: %v", err)
	}
}
