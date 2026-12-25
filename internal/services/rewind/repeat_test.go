package rewind_test

import (
	"fmt"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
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
