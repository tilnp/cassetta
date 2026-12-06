package credits

import "github.com/tilnp/cassetta/internal/domain/keys"

// Artist is one credited artist: the name as submitted and the MusicBrainz id of the LB entry with the same
// identity fold, if any.
type Artist struct {
	Name string
	MBID string
}

// Source says which step of the split order produced a credit's artists (ADR-0008).
type Source int

// The split order, first that applies. LB's MusicBrainz list is no step: the submitted name decides the artists
// and their order (owner decision, 2026-12-06).
const (
	SourceOverride   Source = iota + 1 // an admin override for the raw string
	SourceSubmitter                    // the submitter's list (additional_info.artist_names)
	SourceSeparators                   // the raw string split on separators
)

// Artists picks the artist-field artists by the split order: override > the submitter's list (each entry split by
// the separator rules, so a combined entry is several artists) > separators. A step
// whose list has no names after trimming and deduping falls through to the next; the last step never comes back
// empty. LB's MusicBrainz list (mb) only lends MBIDs, by identity fold (MBIDs).
func (r Rules) Artists(raw string, artistNames []string, mb []MBArtist) ([]Artist, Source) {
	ids := MBIDs(mb)
	if names := dedupe(r.Overrides[raw]); len(names) > 0 {
		return withMBIDs(names, ids), SourceOverride
	}
	if names := dedupe(artistNames); len(names) > 0 {
		var split []string
		for _, n := range names {
			split = append(split, r.Split(n)...)
		}
		return withMBIDs(dedupe(split), ids), SourceSubmitter
	}
	return withMBIDs(r.Split(raw), ids), SourceSeparators
}

// lbNames are the names of LB's MusicBrainz list, for never-split suggestions.
func lbNames(mb []MBArtist) []string {
	names := make([]string, len(mb))
	for i, a := range mb {
		names[i] = a.CreditName
	}
	return names
}

// MBIDs maps the identity fold of each name in LB's MusicBrainz list to the first non-empty MBID given for it.
func MBIDs(mb []MBArtist) map[string]string {
	ids := map[string]string{}
	for _, a := range mb {
		if k := keys.Fold(a.CreditName); k != "" && a.MBID != "" {
			if _, ok := ids[k]; !ok {
				ids[k] = a.MBID
			}
		}
	}
	return ids
}

func withMBIDs(names []string, ids map[string]string) []Artist {
	out := make([]Artist, len(names))
	for i, n := range names {
		out[i] = Artist{Name: n, MBID: ids[keys.Fold(n)]}
	}
	return out
}
