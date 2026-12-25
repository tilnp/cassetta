package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// findPlays is how many plays the biggest find needs in the period.
const findPlays = 5

// Discoveries is what was heard for the first time ever: how much, the new artist played most (nil below findPlays), and the
// new artists with the most plays.
type Discoveries struct {
	Artists, Releases, Tracks int64
	Find                      *Entry
	Top                       []Entry
}

// discoveries is nil when nothing the viewer may know of was new.
func (v view) discoveries() *Discoveries {
	if v.news == nil {
		return nil
	}
	d := &Discoveries{Artists: v.news.Artists.Shown, Releases: v.news.Releases.Shown, Tracks: v.news.Tracks.Shown}
	if v.Admin {
		d.Artists, d.Releases, d.Tracks = v.news.Artists.All, v.news.Releases.All, v.news.Tracks.All
	}
	if d.Artists+d.Releases+d.Tracks == 0 {
		return nil
	}
	for _, a := range v.facts.NewArtists {
		d.Top = append(d.Top, v.artist(a))
	}
	if len(d.Top) > 0 && d.Top[0].Plays >= findPlays {
		d.Find = &d.Top[0]
	}
	return d
}

// newIn counts what was first heard in the span. nil for all time and for a period that contains the first listen, where
// everything is new.
func newIn(sp span, h *rewind.History) *rewind.NewDay {
	if sp.kind == timeframe.AllTime || h.Plays == 0 || timeframe.DayOf(h.First.At) >= sp.first {
		return nil
	}
	var sum rewind.NewDay
	for _, d := range h.NewDays {
		if d.Day < sp.first || d.Day > sp.last {
			continue
		}
		sum.Artists.All += d.Artists.All
		sum.Artists.Shown += d.Artists.Shown
		sum.Releases.All += d.Releases.All
		sum.Releases.Shown += d.Releases.Shown
		sum.Tracks.All += d.Tracks.All
		sum.Tracks.Shown += d.Tracks.Shown
	}
	return &sum
}
