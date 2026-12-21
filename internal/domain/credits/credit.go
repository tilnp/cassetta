package credits

import "github.com/tilnp/cassetta/internal/domain/keys"

// Credit is the list of artists credited on a listen (ADR-0008).
type Credit struct {
	Artists    []Artist // artist-field artists in order, then title feat. artists not already credited; never empty
	Source     Source   // the split step that produced the artist-field artists
	TitleFeats []string // every name parsed from the title's feat. parts: part of the credit's identity
	MB         MBMatch  // how LB's MusicBrainz list compares with Artists, for merge suggestions
	// NeverSplitSuggestions are LB names that appear whole in the split artist field (or submitter's list entry) or
	// a title feat. part
	// (Rules.SplitSuggestions); nil when none. For the suggestions UI: they change no split.
	NeverSplitSuggestions []string
}

// featSeparator also splits a title's feat. part: "feat. A & B" credits two artists.
const featSeparator = " & "

// Credit builds a listen's credit: the artist-field artists by the split order (Artists), then the artists named in
// the title's feat. parts (keys.Track returns them) appended without duplicates. Every artist takes the MBID of
// the LB entry with its identity fold.
func (r Rules) Credit(raw string, artistNames []string, mb []MBArtist, featParts []string) Credit {
	artists, src := r.Artists(raw, artistNames, mb)
	feats := r.TitleFeats(featParts)
	var suggestions []string
	names := lbNames(mb)
	switch src {
	case SourceSeparators:
		suggestions = r.SplitSuggestions(raw, mb)
	case SourceSubmitter:
		idx := r.lbIndex(names)
		for _, n := range artistNames {
			suggestions = append(suggestions, r.suggest(n, idx)...)
		}
	}
	if len(featParts) > 0 {
		fr := r.featRules()
		idx := fr.lbIndex(names)
		for _, p := range featParts {
			suggestions = append(suggestions, fr.suggest(p, idx)...)
		}
	}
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
	return Credit{
		Artists: artists, Source: src, TitleFeats: feats, MB: compareMB(mb, artists),
		NeverSplitSuggestions: dedupe(suggestions),
	}
}

// TitleFeats splits a title's raw feat. parts into names: the separators plus " & ", also at a part's edge (edged),
// with the never-split list applied, deduped by fold. No parts, or only blank ones, give nil.
func (r Rules) TitleFeats(parts []string) []string {
	fr := r.featRules()
	var names []string
	for _, p := range parts {
		names = append(names, fr.Split(edged(p))...)
	}
	return dedupe(names)
}

// featRules are the rules for a title's feat. part: the separators plus " & ", the same never-split list.
func (r Rules) featRules() Rules {
	return Rules{Separators: append(append([]string(nil), r.Separators...), featSeparator), NeverSplit: r.NeverSplit}
}
