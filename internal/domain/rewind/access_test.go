package rewind_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// What guests may open on an installation that had no Rewind follows the calendar kinds they had (ADR-0034): off stays off, on
// gets the default reach, and all time starts off.
func TestAccessFromKinds(t *testing.T) {
	year := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 5}}
	month := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 12}}
	week := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 4}}
	off := func(k rewind.KindAccess) rewind.KindAccess { k.Enabled = false; return k }
	for _, c := range []struct {
		name  string
		kinds []timeframe.Kind
		want  rewind.Access
	}{
		{"the defaults of 0.3", []timeframe.Kind{timeframe.Last30Days, timeframe.Month, timeframe.Year, timeframe.AllTime}, rewind.Access{Year: year, Month: month, Week: off(week)}},
		{"nothing for guests", nil, rewind.Access{Year: off(year), Month: off(month), Week: off(week)}},
		{"every kind", timeframe.Kinds(), rewind.Access{Year: year, Month: month, Week: week}},
		{"only the week", []timeframe.Kind{timeframe.Week, timeframe.Day}, rewind.Access{Year: off(year), Month: off(month), Week: week}},
	} {
		if got := rewind.AccessFromKinds(c.kinds); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// A new installation opens years and months, whatever the overview's periods for guests are (ADR-0034).
func TestDefaultAccess(t *testing.T) {
	want := rewind.Access{
		Year: rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 5}}, Month: rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 12}},
		Week: rewind.KindAccess{Reach: rewind.Reach{Previous: 4}},
	}
	if got := rewind.DefaultAccess(); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

func TestAccessValid(t *testing.T) {
	for _, c := range []struct {
		previous int
		valid    bool
	}{{0, true}, {999, true}, {-1, false}, {1000, false}} {
		for i, set := range []func(*rewind.Access, int){
			func(a *rewind.Access, n int) { a.Year.Previous = n },
			func(a *rewind.Access, n int) { a.Month.Previous = n },
			func(a *rewind.Access, n int) { a.Week.Previous = n; a.Week.All = true }, // kept though it doesn't count
		} {
			a := rewind.AccessFromKinds(nil)
			set(&a, c.previous)
			if a.Valid() != c.valid {
				t.Errorf("a reach of %d (%d): valid %v", c.previous, i, a.Valid())
			}
		}
	}
}
