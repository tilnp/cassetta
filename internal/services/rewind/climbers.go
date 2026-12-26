package rewind

import (
	"context"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Climbers are the changes in the ten most played artists against the days the period is compared with: those of the ten that
// have another rank now, in the order of the ranks, and those that were among the ten and aren't any more.
type Climbers struct {
	In, Out []Move
}

// Move is an artist's rank then and now; 0 when it wasn't played: Was 0 is a new entry.
type Move struct {
	Artist   Entry
	Was, Now int64
}

// climbers is nil without listens on the days it is compared with, or without a change.
func (v view) climbers() *Climbers {
	if v.prev == nil || len(v.artists) == 0 {
		return nil
	}
	var c Climbers
	for i, a := range v.artists {
		if was := v.was[i].Rank; was != a.Rank {
			c.In = append(c.In, Move{Artist: a, Was: was, Now: a.Rank})
		}
	}
	c.Out = v.out
	if len(c.In)+len(c.Out) == 0 {
		return nil
	}
	return &c
}

// left are the top artists of the days before that rank below the top now, or weren't played.
func left(ctx context.Context, tx persistence.RewindTx, before persistence.StatsRange, now *rewind.PeriodScan, top []int64) ([]Move, error) {
	c, err := tx.TopArtists(ctx, before, persistence.Page{Limit: artistsRead})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(c.Entries))
	for i, a := range c.Entries {
		ids[i] = a.ID
	}
	var out []Move
	for i, rank := range now.Standings(ids) {
		a := c.Entries[i]
		if slices.Contains(top, a.ID) || rank.Rank > 0 && rank.Rank <= artistsRead { // an equal of the tenth is still in
			continue
		}
		then := a.Rank
		a.Plays, a.DurationMS, a.Rank = rank.Plays, 0, rank.Rank
		out = append(out, Move{Artist: a, Was: then, Now: rank.Rank})
	}
	return out, nil
}
