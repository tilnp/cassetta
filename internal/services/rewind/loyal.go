package rewind

import (
	"slices"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

const maxLoyal = 10

// Loyal are the artists that were in the top ten of every full month of the year, or of every year of all time, and how many
// of those there were; a month or a year in which nothing the charts show was heard isn't one of them. Artists are the first
// maxLoyal of Count.
type Loyal struct {
	Artists []Entry
	Count   int
	Parts   int
}

func (v view) loyal() *Loyal {
	if len(v.favourites) == 0 {
		return nil
	}
	out := &Loyal{Count: v.loyalists, Parts: v.parts}
	for _, a := range v.favourites {
		e := v.artist(rewind.Ranked{ID: a.ID, Plays: a.Plays})
		e.Rank = a.Rank
		out.Artists = append(out.Artists, e)
	}
	return out
}

// loyalOf are the artists in the top ten of every part of the span that counts, and how many parts do: a year needs 3 months
// that are over, all time 2 years, the current one too.
func loyalOf(sp span, parts []rewind.Bucket) (artists []int64, n int) {
	if !rewind.CardLoyal.On(sp.kind) {
		return nil, 0
	}
	least := map[timeframe.Kind]int{timeframe.Year: 3, timeframe.AllTime: 2}[sp.kind]
	for _, b := range parts {
		if len(b.Artists) == 0 || sp.kind == timeframe.Year && !sp.over && rewind.Of(timeframe.Month, b.First).Last >= sp.last {
			continue
		}
		if n++; n == 1 {
			artists = slices.Clone(b.Artists)
		}
		top := make(map[int64]struct{}, len(b.Artists))
		for _, a := range b.Artists {
			top[a] = struct{}{}
		}
		artists = slices.DeleteFunc(artists, func(a int64) bool { _, ok := top[a]; return !ok })
	}
	if n < least {
		return nil, 0
	}
	return artists, n
}
