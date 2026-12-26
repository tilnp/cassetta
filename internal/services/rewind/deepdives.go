package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// DeepDive is an album and how many different tracks of it were played: at least five, never "all", since nobody knows how
// many it has.
type DeepDive struct {
	Release Entry
	Tracks  int64
}

func (v view) deepDives() (out []DeepDive) {
	if v.span.kind == timeframe.Week {
		return nil
	}
	for _, r := range v.facts.DeepDives {
		out = append(out, DeepDive{Release: v.release(r.Release, 0), Tracks: r.Tracks})
	}
	return out
}
