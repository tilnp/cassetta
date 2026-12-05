// Package credits turns a listen's artist fields into the list of credited artists (ADR-0008): the split order
// (override, MusicBrainz list, the submitter's list, separators), the never-split list, the artists named in the
// title's feat. part, and the canonical JSON of the lists that are part of a credit's identity.
package credits

import (
	"strings"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Rules are the admin settings that steer splitting (ADR-0008). Changing them re-splits credits through the
// rebuild path (ADR-0028).
type Rules struct {
	// Separators split a raw artist string, matched case-insensitively.
	Separators []string
	// NeverSplit names contain a separator but are one artist. They match by identity fold, only as whole
	// separator-delimited parts, so "Tyler, The Creatorz" still splits.
	NeverSplit []string
	// Overrides map a raw artist string, matched exactly, to its artists in order (credit_split_overrides).
	Overrides map[string][]string
}

// DefaultRules are the rules of a fresh installation.
func DefaultRules() Rules {
	return Rules{
		Separators: []string{", ", "•", " feat. ", " ft. ", " featuring "},
		NeverSplit: []string{
			"Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young", "Crosby, Stills & Nash",
			"Emerson, Lake & Palmer", "Blood, Sweat & Tears", "Peter, Bjorn and John",
		},
	}
}

// Split splits a raw artist string on the separators, keeping never-split names whole (the longest match wins).
// Parts are trimmed, empty parts dropped and duplicates (by identity fold) removed, keeping the first spelling. A
// string that splits to nothing stays one artist, so the result is never empty; for a blank string that one artist
// is blank (resolve rejects such listens).
func (r Rules) Split(raw string) []string {
	var segs [][2]int // [start, end) of each part between separators
	start := 0
	for i := 0; i < len(raw); {
		if n := r.separatorAt(raw, i); n > 0 {
			segs = append(segs, [2]int{start, i})
			i += n
			start = i
			continue
		}
		i++
	}
	segs = append(segs, [2]int{start, len(raw)})
	never := map[string]bool{}
	for _, n := range r.NeverSplit {
		never[keys.Fold(n)] = true
	}
	var parts []string
	for i := 0; i < len(segs); {
		end := i
		for j := i + 1; j < len(segs); j++ {
			if never[keys.Fold(raw[segs[i][0]:segs[j][1]])] {
				end = j
			}
		}
		parts = append(parts, raw[segs[i][0]:segs[end][1]])
		i = end + 1
	}
	if names := dedupe(parts); len(names) > 0 {
		return names
	}
	return []string{strings.TrimSpace(raw)}
}

// separatorAt returns the length of the longest separator starting at s[i], or 0.
func (r Rules) separatorAt(s string, i int) int {
	n := 0
	for _, sep := range r.Separators {
		if len(sep) > n && len(s)-i >= len(sep) && strings.EqualFold(s[i:i+len(sep)], sep) {
			n = len(sep)
		}
	}
	return n
}

// dedupe trims names, drops empty ones and keeps the first of each identity fold.
func dedupe(names []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		k := keys.Fold(n)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, n)
	}
	return out
}
