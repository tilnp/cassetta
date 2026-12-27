package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/stats"
)

func (v view) coverWall() []Entry {
	if len(v.wall) < rewind.WallLeast {
		return nil
	}
	return v.shown(v.wall, stats.UntitledRelease, v.Covers())
}

// wallOf are the first albums that have a cover.
func wallOf(releases []Entry) (with []Entry) {
	for _, e := range releases {
		if e.CoverMBID != "" && len(with) < rewind.WallCovers {
			with = append(with, e)
		}
	}
	return with
}
