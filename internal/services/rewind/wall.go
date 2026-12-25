package rewind

import "github.com/tilnp/cassetta/internal/services/stats"

// A cover wall has wallCovers covers, or, when there are fewer, at least WallLeast. A guest whose top lists are capped below
// wallCovers gets WallLeast (ADR-0034).
const (
	wallCovers = 18
	WallLeast  = 9
)

func (v view) coverWall() []Entry {
	n := wallCovers
	if v.limit < wallCovers {
		n = WallLeast
	}
	if len(v.wall) < WallLeast {
		return nil
	}
	return v.shown(v.wall, stats.UntitledRelease, n)
}

// wallOf are the first albums that have a cover.
func wallOf(releases []Entry) (with []Entry) {
	for _, e := range releases {
		if e.CoverMBID != "" && len(with) < wallCovers {
			with = append(with, e)
		}
	}
	return with
}
