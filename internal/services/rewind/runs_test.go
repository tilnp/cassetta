package rewind_test

import (
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func runs(r rewind.Rewind) (session, binge string) {
	session, binge = "none", "none"
	if s := r.Session; s != nil {
		session = fmt.Sprintf("%d s, %d listens %s", s.Seconds, s.Plays, s.Date)
	}
	if b := r.Binge; b != nil {
		binge = fmt.Sprintf("%s %d %s", b.Artist.Name, b.Artist.Plays, b.Date)
	}
	return session, binge
}

func TestSessionAndBinge(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(5, f.play("2025-03-03 23:50", "Alpha", "One", "LP"))...) // Alpha 12 in a row, over midnight and with a break
	f.add(f.times(7, with(f.play("2025-03-04 09:00", "", "Two", "LP"), "Beta", "Alpha"))...)
	f.add(f.play("2025-03-04 09:10", "Beta", "Three", "LP"))
	f.add(f.times(20, f.play("2025-03-05 10:00", "Hush", "Secret", "LP"))...) // the longest session, by a hidden artist
	f.add(f.times(60, f.play("2025-03-06 10:00", "Gone", "Gone", "LP"))...)
	f.add(f.times(9, f.play("2025-04-06 10:00", "Alpha", "One", "LP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	closed := everything
	closed.SingleDays = false
	for address, want := range map[string][2]string{
		"2025-W10": {"1320 s, 20 listens 2025-03-05", "Alpha 12 2025-03-03"},
		"2025-03":  {"1320 s, 20 listens 2025-03-05", "Alpha 12 2025-03-03"},
		"2025":     {"1320 s, 20 listens 2025-03-05", "Alpha 12 2025-03-03"},
		"all":      {"1320 s, 20 listens 2025-03-05", "Alpha 12 2025-03-03"},
		"2025-04":  {"660 s, 9 listens 2025-04-06", "none"},
		"2025-02":  {"none", "none"},
	} {
		if s, b := runs(f.open(admin(t), address)); s != want[0] || b != want[1] {
			t.Errorf("%s: %s; %s; want %q", address, s, b, want)
		}
		f.guests(everything)
		if s, b := runs(f.open(t.Context(), address)); s != want[0] || b != want[1] {
			t.Errorf("a guest, %s: %s; %s; want %q", address, s, b, want)
		}
		f.guests(closed) // no date at all, though the week and the month are open
		r := f.open(t.Context(), address)
		if r.Session != nil && r.Session.Date.String() != "" || r.Binge != nil && r.Binge.Date.String() != "" {
			s, b := runs(r)
			t.Errorf("a guest without single days, %s: %s; %s", address, s, b)
		}
	}
}
