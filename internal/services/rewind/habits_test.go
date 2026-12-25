package rewind_test

import (
	"reflect"
	"testing"

	"github.com/tilnp/cassetta/internal/services/rewind"
)

func TestHabits(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(3, f.play("2025-03-03 00:57", "Alpha", "One", "LP"))...) // a Monday: 00:57, 00:58, 00:59
	f.add(f.times(4, f.play("2025-03-04 22:58", "Alpha", "One", "LP"))...) // a Tuesday: two before 23:00
	f.add(f.play("2025-03-09 23:59", "Hush", "One", "LP"))                 // a Sunday, hidden: it counts
	f.add(f.times(9, f.play("2025-03-09 12:00", "Gone", "Gone", "LP"))...)
	f.excludeGone()
	f.hide("artists", "Hush")
	clock := &rewind.Clock{Peak: 0} // as many plays as at 23, but earlier
	clock.Hours[0], clock.Hours[22], clock.Hours[23] = 3, 2, 3
	weekdays := &rewind.Weekdays{Days: [7]int64{3, 4, 0, 0, 0, 0, 1}, Peak: 1}

	allowed, closed := everything, everything
	closed.ListeningHabits = false
	for _, tc := range []struct {
		address  string
		weekdays *rewind.Weekdays
	}{{"2025-W10", nil}, {"2025-03", weekdays}, {"2025", weekdays}, {"all", weekdays}} {
		f.guests(allowed)
		for who, got := range map[string]rewind.Rewind{"admin": f.open(admin(t), tc.address), "a guest who may": f.open(t.Context(), tc.address)} {
			if !reflect.DeepEqual(got.Clock, clock) || !reflect.DeepEqual(got.Weekdays, tc.weekdays) {
				t.Errorf("%s, %s: %+v, %+v", who, tc.address, got.Clock, got.Weekdays)
			}
		}
		f.guests(closed)
		if got := f.open(t.Context(), tc.address); got.Clock != nil || got.Weekdays != nil {
			t.Errorf("a guest who may not, %s: %+v, %+v", tc.address, got.Clock, got.Weekdays)
		}
	}
	if got := f.open(admin(t), "2025-02"); got.Clock != nil || got.Weekdays != nil {
		t.Errorf("without listens: %+v, %+v", got.Clock, got.Weekdays)
	}
}
