package rewind

import "github.com/tilnp/cassetta/internal/services/stats"

// A cover wall has wallCovers covers, or, when there are fewer, at least wallLeast. A guest whose top lists are capped below
// wallCovers gets wallLeast (ADR-0034).
const (
	wallCovers = 18
	wallLeast  = 9
)

func (v view) coverWall() []Entry {
	n := wallCovers
	if v.limit < wallCovers {
		n = wallLeast
	}
	var with []Entry
	for _, e := range v.releases {
		if e.CoverMBID != "" {
			with = append(with, e)
		}
	}
	if len(with) < wallLeast {
		return nil
	}
	return v.shown(with, stats.UntitledRelease, n)
}
