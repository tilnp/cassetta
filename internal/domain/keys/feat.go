package keys

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// featGroup is the content of a bracketed feat. part: "feat. X", "feat X", "ft. X" or "featuring X".
	featGroup = regexp.MustCompile(`(?i)^(?:feat\.?|ft\.|featuring)\s+(\S.*)$`)
	// featInline starts an unbracketed feat. part: " feat. X", " ft. X" or " featuring X".
	featInline = regexp.MustCompile(`(?i) (?:feat\.|ft\.|featuring) `)
)

// stripFeats removes feat. parts from cleaned title s and returns what is left and each part's raw text in title
// order: every top-level bracket group that holds a feat. part, and every top-level unbracketed one, which runs to
// the end, the next dashed tail or the next bracket of the original title. "with" is never a feat. (ADR-0010).
// Removed parts are blanked in place, so the words around a part stay apart. The work is linear in len(s).
func stripFeats(s string) (rest string, feats []string) {
	type part struct {
		from, to int
		text     string
	}
	var parts []part
	for _, g := range topGroups(s) {
		if m := featGroup.FindStringSubmatch(s[g[0]+1 : g[1]-1]); m != nil {
			parts = append(parts, part{g[0], g[1], strings.TrimSpace(m[1])})
		}
	}
	depth, stop := depths(s), stops(s)
	end := 0 // an inline part runs over any later match inside it
	for _, m := range featInline.FindAllStringIndex(s, -1) {
		if m[0] < end || depth[m[0]] != 0 {
			continue
		}
		to := stop[m[1]]
		if name := strings.TrimSpace(s[m[1]:to]); name != "" {
			parts = append(parts, part{m[0], to, name})
			end = to
		}
	}
	slices.SortFunc(parts, func(x, y part) int { return x.from - y.from })
	b := []byte(s)
	for _, p := range parts {
		for i := p.from; i < p.to; i++ {
			b[i] = ' '
		}
		feats = append(feats, p.text)
	}
	rest = clean(string(b))
	if len(parts) > 0 {
		rest = dropDanglingDashes(rest)
	}
	return rest, feats
}

// dropDanglingDashes removes the dash separators a removed part left behind: one that now starts or ends the
// title, or is followed directly by another ("Song - (feat. X) - Remix" → "Song - Remix"). s is cleaned, so its
// words are single-space separated.
func dropDanglingDashes(s string) string {
	isDash := func(w string) bool { return w == "-" || w == "–" || w == "—" }
	words := strings.Split(s, " ")
	out := words[:0]
	for i, w := range words {
		if isDash(w) && (len(out) == 0 || i == len(words)-1 || isDash(words[i+1])) {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// depths returns the bracket depth before each byte of s (and at len(s)).
func depths(s string) []int {
	d := make([]int, len(s)+1)
	for i := 0; i < len(s); i++ {
		d[i+1] = d[i]
		switch s[i] {
		case '(', '[':
			d[i+1]++
		case ')', ']':
			d[i+1] = max(0, d[i]-1)
		}
	}
	return d
}

// stops returns, for each index i of s (and len(s)), the first index ≥ i where an unbracketed feat. part ends: a
// bracket or a dash separator, else len(s).
func stops(s string) []int {
	st := make([]int, len(s)+1)
	st[len(s)] = len(s)
	for i := len(s) - 1; i >= 0; i-- {
		st[i] = st[i+1]
		if s[i] == '(' || s[i] == '[' {
			st[i] = i
		}
		for _, d := range dashes {
			if strings.HasPrefix(s[i:], d) {
				st[i] = i
			}
		}
	}
	return st
}

// topGroups returns the [start, end) spans of s's top-level bracket groups, brackets included. Round and square
// brackets nest together; an unclosed group ends the scan.
func topGroups(s string) [][2]int {
	var out [][2]int
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[':
			if depth == 0 {
				start = i
			}
			depth++
		case ')', ']':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 {
				out = append(out, [2]int{start, i + 1})
			}
		}
	}
	return out
}
