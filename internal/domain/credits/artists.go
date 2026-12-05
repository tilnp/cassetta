package credits

import "github.com/tilnp/cassetta/internal/domain/keys"

// Artist is one credited artist: the name as credited and its MusicBrainz id when the MusicBrainz list supplied it.
type Artist struct {
	Name string
	MBID string
}

// Source says which step of the split order produced a credit's artists (ADR-0008).
type Source int

// The split order, first that applies.
const (
	SourceOverride    Source = iota + 1 // an admin override for the raw string
	SourceMusicBrainz                   // LB's MusicBrainz list (mbid_mapping.artists)
	SourceSubmitter                     // the submitter's list (additional_info.artist_names)
	SourceSeparators                    // the raw string split on separators
)

// Artists picks the artist-field artists by the split order: override > MusicBrainz list > the submitter's list >
// separators. A step whose list has no names after trimming and deduping falls through to the next; the last step
// never comes back empty.
func (r Rules) Artists(raw string, artistNames []string, mb []MBArtist) ([]Artist, Source) {
	if names := dedupe(r.Overrides[raw]); len(names) > 0 {
		return plain(names), SourceOverride
	}
	if a := dedupeMB(mb); len(a) > 0 {
		return a, SourceMusicBrainz
	}
	if names := dedupe(artistNames); len(names) > 0 {
		return plain(names), SourceSubmitter
	}
	return plain(r.Split(raw)), SourceSeparators
}

func plain(names []string) []Artist {
	out := make([]Artist, len(names))
	for i, n := range names {
		out[i] = Artist{Name: n}
	}
	return out
}

// dedupeMB is dedupe for the MusicBrainz list: the first entry of each fold keeps its MBID.
func dedupeMB(list []MBArtist) []Artist {
	var out []Artist
	seen := map[string]bool{}
	for _, a := range list {
		names := dedupe([]string{a.CreditName})
		if len(names) == 0 || seen[keys.Fold(names[0])] {
			continue
		}
		seen[keys.Fold(names[0])] = true
		out = append(out, Artist{Name: names[0], MBID: a.MBID})
	}
	return out
}
