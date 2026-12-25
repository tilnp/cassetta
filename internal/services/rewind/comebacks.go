package rewind

import (
	"cmp"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// comebacksOf is how many comebacks a period of the kind shows: of all time only the longest, in a week none.
func comebacksOf(kind timeframe.Kind) int {
	switch kind {
	case timeframe.Week:
		return 0
	case timeframe.AllTime:
		return 1
	default:
		return 3
	}
}

// Comeback is an artist heard again after at least half a year: how many whole months, and when it was last heard before
// and first heard after, as exactly as the viewer may know.
type Comeback struct {
	Artist     Entry
	Months     int
	Last, Back rewind.Date
}

func (v view) comebacks() (out []Comeback) {
	for _, g := range v.gaps {
		out = append(out, Comeback{
			Artist: v.artist(rewind.Ranked{ID: g.Artist}), Months: g.Months(),
			Last: v.Date(timeframe.DayOf(g.Last)), Back: v.Date(timeframe.DayOf(g.Back)),
		})
	}
	return out
}

// gapsIn are the longest gaps that ended in the span, one per artist, whose artist was heard often enough again before its end.
func gapsIn(sp span, h *rewind.History) []rewind.Gap {
	if comebacksOf(sp.kind) == 0 {
		return nil
	}
	longest := map[int64]rewind.Gap{}
	var artists []int64 // in the order they came back
	for _, g := range within(h.Gaps, sp, func(g rewind.Gap) int64 { return g.Back }) {
		if timeframe.DayOf(g.Fifth) > sp.last {
			continue
		}
		was, ok := longest[g.Artist]
		if !ok {
			artists = append(artists, g.Artist)
		}
		if !ok || compareGaps(g, was) < 0 {
			longest[g.Artist] = g
		}
	}
	var gaps []rewind.Gap
	for _, a := range artists {
		gaps = append(gaps, longest[a])
	}
	return best(gaps, comebacksOf(sp.kind), compareGaps)
}

// compareGaps puts the longest one first, of equals the earlier one.
func compareGaps(a, b rewind.Gap) int {
	return cmp.Or(cmp.Compare(b.Back-b.Last, a.Back-a.Last), cmp.Compare(a.Back, b.Back))
}
