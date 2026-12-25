package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// topEntries is how many entries a top list's card has at most.
const topEntries = 5

// TopArtists are the most played artists, the first one with its share of all plays (0 to 1) and when it was first heard,
// ever, as exactly as the viewer may know.
type TopArtists struct {
	Entries []Entry
	Share   float64
	Since   rewind.Date
}

func (v view) topArtists() *TopArtists {
	if len(v.artists) == 0 {
		return nil
	}
	return &TopArtists{
		Entries: v.artists[:min(topEntries, len(v.artists))],
		Share:   float64(v.artists[0].Plays) / float64(v.facts.Plays),
		Since:   v.Date(v.since),
	}
}

func (v view) topReleases() []Entry { return v.shown(v.releases, stats.UntitledRelease, topEntries) }

func (v view) topTracks() []Entry { return v.shown(v.tracks, stats.UntitledTrack, topEntries) }

// shown are the first n tracks or releases of a list as the viewer sees them; nil when there are none.
func (v view) shown(entries []Entry, untitled string, n int) []Entry {
	if len(entries) == 0 {
		return nil
	}
	entries = entries[:min(n, len(entries))]
	if v.Admin {
		return entries
	}
	out := make([]Entry, len(entries))
	for i, e := range entries {
		out[i] = stats.ForGuest(e, untitled)
	}
	return out
}
