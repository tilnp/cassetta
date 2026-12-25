package rewind_test

import (
	"fmt"
	"strings"
	"testing"

	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

func milestones(ms []rewind.Milestone) string {
	var out []string
	for _, m := range ms {
		out = append(out, fmt.Sprintf("%s %d %s", m.Entry.Name, m.Plays, m.Date))
	}
	return strings.Join(out, ", ")
}

func TestEntityMilestones(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(99, f.play("2024-12-01 10:00", "Alpha", "One (feat. Hush)", "LP (feat. Hush)"))...)
	f.add(f.times(160, f.play("2025-03-03 10:00", "Alpha", "One (feat. Hush)", "LP (feat. Hush)"))...) // to 259
	f.add(f.times(120, f.play("2025-03-04 10:00", "Beta", "Two", "EP"))...)
	f.add(f.times(110, f.play("2025-03-05 10:00", "Gamma", "Three", "EP"))...)
	f.add(f.times(105, f.play("2025-03-06 10:00", "Delta", "Four", "EP"))...)
	f.add(f.times(300, f.play("2025-03-02 10:00", "Hush", "Secret", "Hidden"))...)
	f.add(f.times(300, f.play("2025-03-01 10:00", "Gone", "Gone", "Gone"))...)
	f.add(f.times(24, f.play("2025-04-01 10:00", "Epsilon", "Five", "EP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	f.guests(everything)
	for address, want := range map[string][3]string{
		"2025-03": {
			"Alpha 250 2025-03-03, Beta 100 2025-03-04, Gamma 100 2025-03-05",
			"LP (feat. Hush) 250 2025-03-03, EP 100 2025-03-04, EP 100 2025-03-05", // each artist's own EP
			"One (feat. Hush) 200 2025-03-03, Two 100 2025-03-04, Three 100 2025-03-05",
		},
		"2024": {"", "LP (feat. Hush) 50 2024-12-01", "One (feat. Hush) 50 2024-12-01"},
		"all": {
			"Alpha 250 2025-03-03, Beta 100 2025-03-04, Gamma 100 2025-03-05",
			"LP (feat. Hush) 250 2025-03-03, EP 100 2025-03-04, EP 100 2025-03-05",
			"One (feat. Hush) 200 2025-03-03, Two 100 2025-03-04, Three 100 2025-03-05",
		},
		"2025-04": {},
	} {
		r := f.open(admin(t), address).Reached
		if got := [3]string{milestones(r.Artists), milestones(r.Releases), milestones(r.Tracks)}; got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
		for i := range want {
			want[i] = strings.ReplaceAll(want[i], " (feat. Hush)", "")
		}
		r = f.open(t.Context(), address).Reached
		if got := [3]string{milestones(r.Artists), milestones(r.Releases), milestones(r.Tracks)}; got != want {
			t.Errorf("a guest, %s: %q, want %q", address, got, want)
		}
	}
	f.guests(domain.Access{Month: domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}}})
	if got, want := milestones(f.open(t.Context(), "2025-03").Reached.Artists), "Alpha 250 2025-03, Beta 100 2025-03, Gamma 100 2025-03"; got != want {
		t.Errorf("a guest with months: %s, want %s", got, want)
	}
}

// Artists that reach a number with the same play are in the order of their names, whatever the credit's.
func TestEntityMilestonesOfOneCredit(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(100, with(f.play("2025-03-03 10:00", "", "One", "LP"), "D", "B", "C", "A"))...)
	if got, want := milestones(f.open(admin(t), "2025").Reached.Artists), "A 100 2025-03-03, B 100 2025-03-03, C 100 2025-03-03"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}
