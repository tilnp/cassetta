package credits

import "github.com/tilnp/cassetta/internal/domain/keys"

// Credit is the list of artists credited on a listen (ADR-0008).
type Credit struct {
	Artists    []Artist // artist-field artists in order, then title feat. artists not already credited; never empty
	Source     Source   // the split step that produced the artist-field artists
	TitleFeats []string // every name parsed from the title's feat. parts: part of the credit's identity
	MB         MBMatch  // how LB's MusicBrainz list compares with Artists, for merge suggestions
}

// featSeparator also splits a title's feat. part: "feat. A & B" credits two artists.
const featSeparator = " & "

// Credit builds a listen's credit: the artist-field artists by the split order (Artists), then the artists named in
// the title's feat. parts (keys.Track returns them) appended without duplicates. Every artist takes the MBID of
// the LB entry with its identity fold.
func (r Rules) Credit(raw string, artistNames []string, mb []MBArtist, featParts []string) Credit {
	artists, src := r.Artists(raw, artistNames, mb)
	feats := r.titleFeats(featParts, lbNames(mb))
	ids := MBIDs(mb)
	seen := map[string]bool{}
	for _, a := range artists {
		seen[keys.Fold(a.Name)] = true
	}
	for _, f := range feats {
		if k := keys.Fold(f); !seen[k] {
			seen[k] = true
			artists = append(artists, Artist{Name: f, MBID: ids[k]})
		}
	}
	return Credit{Artists: artists, Source: src, TitleFeats: feats, MB: compareMB(mb, artists)}
}

// TitleFeats splits a title's raw feat. parts into names: the separators plus " & ", with the never-split list
// applied, deduped by fold. No parts, or only blank ones, give nil.
func (r Rules) TitleFeats(parts []string) []string { return r.titleFeats(parts, nil) }

// titleFeats is TitleFeats with the names from LB's MusicBrainz list kept whole, as in the artist field.
func (r Rules) titleFeats(parts, lbNames []string) []string {
	fr := Rules{Separators: append(append([]string(nil), r.Separators...), featSeparator), NeverSplit: r.NeverSplit}
	var names []string
	for _, p := range parts {
		names = append(names, fr.split(p, lbNames)...)
	}
	return dedupe(names)
}
