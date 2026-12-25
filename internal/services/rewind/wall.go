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
	var with []Entry
	for _, e := range v.releases {
		if e.CoverMBID != "" {
			with = append(with, e)
		}
	}
	if len(with) < WallLeast {
		return nil
	}
	return v.shown(with, stats.UntitledRelease, n)
}
