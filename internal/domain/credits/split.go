// Package credits turns a listen's artist fields into the list of credited artists (ADR-0008): the split order
// (override, the submitter's list, separators), the never-split list, the artists named in the title's feat. part,
// the MBIDs lent by LB's MusicBrainz list, and the canonical JSON of the lists that are part of a credit's identity.
package credits

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Rules are the admin settings that steer splitting (ADR-0008). Changing them re-splits credits through the
// rebuild path (ADR-0028).
type Rules struct {
	// Separators split a raw artist string, matched case-insensitively, a space as any white space (separatorLen).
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
		NeverSplit: []string{"Tyler, The Creator", "Earth, Wind & Fire", "Crosby, Stills, Nash & Young"},
	}
}

// Split splits a raw artist string into artists. Its feat. parts come off first, by the parser titles use
// (keys.NameFeats; ADR-0008 amendment of 2026-12-20): "Alpha (feat. Hush)" is Alpha and Hush. What is left splits
// on the separators, keeping never-split names whole (the longest match wins); then the parts' names follow, split
// like a title's feat. part (the separators and " & "). A name that is nothing but feat. parts stays one artist.
// Names are trimmed, empty ones dropped and duplicates (by identity fold) removed, keeping the first spelling. A
// string that splits to nothing stays one artist, so the result is never empty; for a blank string that one artist is
// blank (resolve rejects such listens). A part's name isn't parsed for feat. parts again, which keeps the work linear.
func (r Rules) Split(raw string) []string {
	rest, feats, only := keys.NameFeats(raw)
	if only {
		return []string{strings.TrimSpace(raw)}
	}
	if len(feats) == 0 {
		return r.splitter().split(rest)
	}
	// What is left has its spaces collapsed, so a separator that ended raw lost its trailing space: "Alpha (feat.
	// Hush), Beta, " leaves "Alpha, Beta,". Not at the start, where a leading "feat. A" stays a name.
	// Every split adds to one list, each name folded once: a name may hold thousands of artists and parts.
	d := newDeduper()
	r.splitter().splitInto(&d, rest+" ")
	fs := r.featRules().splitter() // once, not for every part
	for _, f := range feats {
		fs.splitInto(&d, edged(f))
	}
	return d.out
}

// edged is a feat. part's name with a space at either end. The name is trimmed, and a part may have been cut from
// it ("Hush & (feat. Cee)" names "Hush &" and "Cee"), so a separator at its edge has lost its outer space; with it
// back, the separator still separates: "Hush," and "Hush &" are Hush (A5 re-review).
func edged(name string) string { return " " + name + " " }

// splitter splits on a rule set's separators, its never-split names read once (r.splitter).
type splitter struct {
	r     Rules
	never map[string]bool // the never-split names' folds
	span  int             // the most parts a never-split name has
}

// splitter reads r's never-split names for split. A never-split name spans at most as many parts as its longest
// entry has, so split's look-ahead is bounded by that, which keeps the work linear in the input even for a huge
// string.
func (r Rules) splitter() splitter {
	sp := splitter{r: r, never: map[string]bool{}}
	for _, n := range r.NeverSplit {
		if k := keys.Fold(n); k != "" {
			sp.never[k] = true
			sp.span = max(sp.span, len(r.segments(n)))
		}
	}
	return sp
}

// split is Split without the feat. parts: raw split on the separators, never-split names kept whole.
func (sp splitter) split(raw string) []string {
	d := newDeduper()
	sp.splitInto(&d, raw)
	if len(d.out) > 0 {
		return d.out
	}
	return []string{strings.TrimSpace(raw)}
}

// splitInto adds raw's names, split as split does, to d. When none is a name, raw trimmed is one, unless it is
// blank.
func (sp splitter) splitInto(d *deduper, raw string) {
	segs := sp.r.segments(raw)
	named := false
	for i := 0; i < len(segs); {
		end := i
		for j := i + 1; j < min(len(segs), i+sp.span); j++ {
			if sp.never[keys.Fold(raw[segs[i][0]:segs[j][1]])] {
				end = j
			}
		}
		named = d.add(raw[segs[i][0]:segs[end][1]]) || named
		i = end + 1
	}
	if !named {
		d.add(raw)
	}
}

// deduper collects names trimmed, without empty ones, keeping the first of each identity fold.
type deduper struct {
	out  []string
	seen map[string]bool
}

func newDeduper() deduper { return deduper{seen: map[string]bool{}} }

// add adds n trimmed unless its fold is empty or seen, and returns whether it is a name (a fold not empty).
func (d *deduper) add(n string) bool {
	n = strings.TrimSpace(n)
	k := keys.Fold(n)
	if k == "" {
		return false
	}
	if !d.seen[k] {
		d.seen[k] = true
		d.out = append(d.out, n)
	}
	return true
}

// maxLBNameParts bounds the LB names that are suggested: a name of more parts is ignored, so a crafted LB list
// can't make the scan span the whole string (real names have a few parts: "Crosby, Stills, Nash & Young").
const maxLBNameParts = 8

// SplitSuggestions returns the never-split suggestions for a raw string split by the separators: the names from
// LB's MusicBrainz list that appear in it whole (suggest). None when an override for raw replaces splitting.
func (r Rules) SplitSuggestions(raw string, mb []MBArtist) []string {
	if len(dedupe(r.Overrides[raw])) > 0 {
		return nil
	}
	return r.suggest(raw, r.lbIndex(lbNames(mb)))
}

// lbIndex is what suggest looks for under one set of rules: LB's names of 2 to maxLBNameParts parts that the
// never-split list doesn't hold yet, by identity fold in LB's first spelling, and the most parts one has. Built once
// per credit, so the work doesn't grow with the parts or entries times the LB names (ADR-0018).
type lbIndex struct {
	names map[string]string
	span  int
}

func (r Rules) lbIndex(lbNames []string) lbIndex {
	never := map[string]bool{}
	for _, n := range r.NeverSplit {
		never[keys.Fold(n)] = true
	}
	idx := lbIndex{names: map[string]string{}}
	for _, n := range lbNames {
		parts := len(r.segments(n))
		if parts < 2 || parts > maxLBNameParts {
			continue
		}
		if k := keys.Fold(n); k != "" && !never[k] {
			if _, ok := idx.names[k]; !ok {
				idx.names[k] = strings.TrimSpace(n)
			}
			idx.span = max(idx.span, parts)
		}
	}
	return idx
}

// suggest returns, in LB's first spelling and in order of appearance, the LB names (idx, built with the same
// rules) that appear in raw as whole separator-delimited parts (by identity fold). They never change a split: the
// admin decides (ADR-0008 amendment of 2026-12-06).
func (r Rules) suggest(raw string, idx lbIndex) []string {
	if len(idx.names) == 0 {
		return nil
	}
	segs := r.segments(raw)
	var out []string
	for i := range segs {
		for j := i + 1; j < min(len(segs), i+idx.span); j++ {
			if n, ok := idx.names[keys.Fold(raw[segs[i][0]:segs[j][1]])]; ok {
				out = append(out, n)
			}
		}
	}
	return dedupe(out)
}

// segments returns the [start, end) spans of s's parts between separators.
func (r Rules) segments(s string) [][2]int {
	var segs [][2]int
	start := 0
	for i := 0; i < len(s); {
		if n := r.separatorAt(s, i); n > 0 {
			segs = append(segs, [2]int{start, i})
			i += n
			start = i
			continue
		}
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
	}
	return append(segs, [2]int{start, len(s)})
}

// separatorAt returns the length of the longest separator starting at s[i], or 0.
func (r Rules) separatorAt(s string, i int) int {
	n := 0
	for _, sep := range r.Separators {
		n = max(n, separatorLen(s[i:], sep))
	}
	return n
}

// separatorLen returns the length of sep at the start of s, or 0. White space in sep is any one white space character of
// s, and format characters inside a separator are skipped, as the identity fold sees both; but one that stands where the
// space should be is none: "A,B" with a zero-width space after the comma is one artist (ADR-0008 amendment of
// 2026-12-23). Those in sep don't count either. A match never starts with one, and it looks past at most len(sep) runs of
// them, so segments stays linear.
func separatorLen(s, sep string) int {
	// Nearly every position of a name ends here, without the table lookups below: neither ASCII white space nor the
	// separator's first letter in either case.
	if s != "" && sep != "" && ' ' < s[0] && s[0] < utf8.RuneSelf && sep[0] < utf8.RuneSelf && s[0]|0x20 != sep[0]|0x20 {
		return 0
	}
	n := 0
	for _, want := range sep {
		if unicode.Is(unicode.Cf, want) {
			continue
		}
		r, w := utf8.DecodeRuneInString(s[n:])
		for n > 0 && unicode.Is(unicode.Cf, r) {
			n += w
			r, w = utf8.DecodeRuneInString(s[n:])
		}
		if w == 0 || !matches(r, want) {
			return 0
		}
		n += w
	}
	return n
}

// matches reports whether r stands for a separator's want: any white space for white space, else the same letter in either
// case.
func matches(r, want rune) bool {
	switch {
	case r == want:
		return true
	case unicode.IsSpace(want):
		return unicode.IsSpace(r)
	case r < utf8.RuneSelf && want < utf8.RuneSelf && r|0x20 != want|0x20: // most letters after a space, without the work below
		return false
	}
	return strings.EqualFold(string(r), string(want))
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
