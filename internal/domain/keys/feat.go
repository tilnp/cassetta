package keys

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// featGroup is the trimmed content of a bracketed feat. part: "feat. X", "feat.X", "feat X", "ft. X" or
	// "featuring X". Only "feat." may run into the name: "ft.X" ("Ft.Worth") and "featuringX" are words.
	featGroup = regexp.MustCompile(`(?is)^(?:feat\.\s*|(?:feat|ft\.|featuring)\s+)(\S.*)$`)
	// featInline starts an unbracketed feat. part: "feat. X", "feat.X", "ft. X" or "featuring X" after a space, or
	// after a closing bracket (a part right after a removed one: "(feat. A)feat. X").
	featInline = regexp.MustCompile(`(?i)(?:[ )\]]|）|］)(?:feat\.|ft\. |featuring )`)
	// featLeading starts an unbracketed feat. part at the start of a title, for display only (WithoutFeats,
	// question 32): "feat. X", "feat.X" or "featuring X". Not "ft.", so "Ft. Lauderdale" stays a title; the key
	// ignores it (ADR-0010: an unbracketed part follows a word).
	featLeading = regexp.MustCompile(`(?i)^\s*(?:feat\.|featuring )`)
)

// stripFeats removes feat. parts from cleaned title s and returns what is left and each part's raw text in title
// order: every top-level bracket group that holds a feat. part (an unclosed one runs to the end of the title), and
// every top-level unbracketed one, which runs to the end, the next dashed tail or the next bracket of the original
// title. "with" is never a feat. (ADR-0010).
// Removed parts are blanked in place, so the words around a part stay apart. The work is linear in len(s).
func stripFeats(s string) (rest string, feats []string) {
	b, feats := blankFeats(s, false)
	return clean(string(b)), feats
}

// blankFeats is stripFeats before the clean: s with its feat. parts and their dangling dashes blanked, and each
// part's raw text. It works on any string, cleaned or not (WithoutFeats keeps the submitted spelling). leading (for
// display only, never for a key) also takes a featLeading part at the start, which runs like an unbracketed one.
func blankFeats(s string, leading bool) (b []byte, feats []string) {
	type part struct {
		from, to int
		text     string
	}
	var parts []part
	for _, g := range topGroups(s) {
		if m := featGroup.FindStringSubmatch(strings.TrimSpace(s[g.from+g.open : g.to-g.close])); m != nil {
			parts = append(parts, part{g.from, g.to, strings.TrimSpace(m[1])})
		}
	}
	depth, stop := depths(s), stops(s)
	end := 0 // an inline part runs over any later match inside it
	if m := featLeading.FindStringIndex(s); leading && m != nil {
		to := stop[m[1]]
		if name := strings.TrimSpace(s[m[1]:to]); name != "" {
			parts = append(parts, part{m[0], to, name})
			end = to
		}
	}
	for _, m := range featInline.FindAllStringIndex(s, -1) {
		if _, w := bracketAt(s, m[0]); w > 0 {
			m[0] += w // the closing bracket stays
		}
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
	b = []byte(s)
	for _, p := range parts {
		for i := p.from; i < p.to; i++ {
			b[i] = ' '
		}
		feats = append(feats, p.text)
	}
	spans := make([][2]int, len(parts))
	for i, p := range parts {
		spans[i] = [2]int{p.from, p.to}
	}
	dropAdjacentDashes(b, spans)
	return b, feats
}

// dropAdjacentDashes blanks the dash separator a removed part (spans, sorted, already blanked in b) left dangling:
// the dash just before the part when the part ended the title or another dash follows it ("Song - (feat. X)",
// "Song - (feat. X) - Remix"), or the dash just after a part that started the title ("(feat. X) - Song"). Dashes
// elsewhere are the title's own. Neighbours are precomputed, so the work stays linear.
func dropAdjacentDashes(b []byte, spans [][2]int) {
	if len(spans) == 0 {
		return
	}
	n := len(b)
	prev := make([]int, n+1) // prev[i]: the last non-space index before i, or -1
	prev[0] = -1
	for i := 0; i < n; i++ {
		prev[i+1] = prev[i]
		if b[i] != ' ' {
			prev[i+1] = i
		}
	}
	next := make([]int, n+1) // next[i]: the first non-space index at or after i, or n
	next[n] = n
	for i := n - 1; i >= 0; i-- {
		next[i] = next[i+1]
		if b[i] != ' ' {
			next[i] = i
		}
	}
	// dashEnding returns the start of a dash word whose last byte is at i.
	dashEnding := func(i int) (int, bool) {
		for _, d := range []string{"-", "–", "—"} {
			start := i + 1 - len(d)
			if start >= 0 && string(b[start:i+1]) == d && (start == 0 || b[start-1] == ' ') {
				return start, true
			}
		}
		return 0, false
	}
	// dashStarting returns the end of a dash word that starts at i.
	dashStarting := func(i int) (int, bool) {
		for _, d := range []string{"-", "–", "—"} {
			end := i + len(d)
			if end <= n && string(b[i:end]) == d && (end == n || b[end] == ' ') {
				return end, true
			}
		}
		return 0, false
	}
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			b[i] = ' '
		}
	}
	for _, sp := range spans {
		l, r := prev[sp[0]], next[sp[1]]
		_, rightDash := dashStarting(r)
		if l >= 0 {
			if start, ok := dashEnding(l); ok && (r == n || rightDash) {
				blank(start, l+1)
			}
		} else if end, ok := dashStarting(r); ok {
			blank(r, end)
		}
	}
}

// Brackets, to the feat. parser: round and square, ASCII and fullwidth (U+FF08, U+FF09, U+FF3B, U+FF3D), nesting
// together. Only the parser knows the fullwidth ones: tag groups (title.go) are ASCII.
const (
	opening = 1
	closing = -1
)

// bracketAt returns whether a bracket starts at s[i] (opening, closing or 0) and its width in bytes.
func bracketAt(s string, i int) (kind, width int) {
	switch s[i] {
	case '(', '[':
		return opening, 1
	case ')', ']':
		return closing, 1
	case 0xEF:
		switch {
		case strings.HasPrefix(s[i:], "（"), strings.HasPrefix(s[i:], "［"):
			return opening, len("（")
		case strings.HasPrefix(s[i:], "）"), strings.HasPrefix(s[i:], "］"):
			return closing, len("）")
		}
	}
	return 0, 0
}

// depths returns the bracket depth before each byte of s (and at len(s)).
func depths(s string) []int {
	d := make([]int, len(s)+1)
	for i := 0; i < len(s); {
		kind, w := bracketAt(s, i)
		w = max(w, 1)
		for j := i; j < i+w; j++ {
			d[j+1] = d[i]
		}
		switch kind {
		case opening:
			d[i+w]++
		case closing:
			d[i+w] = max(0, d[i]-1)
		}
		i += w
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
		if kind, _ := bracketAt(s, i); kind == opening {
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

// group is a bracket group's [from, to) span, brackets included, and the widths of its brackets. An unclosed group
// runs to the end of s, its close width 0.
type group struct{ from, to, open, close int }

// topGroups returns s's top-level bracket groups, an unclosed one last: it runs to the end of s.
func topGroups(s string) []group {
	var out []group
	depth, start, open := 0, 0, 0
	for i := 0; i < len(s); {
		kind, w := bracketAt(s, i)
		switch kind {
		case opening:
			if depth == 0 {
				start, open = i, w
			}
			depth++
		case closing:
			if depth > 0 {
				if depth--; depth == 0 {
					out = append(out, group{start, i + w, open, w})
				}
			}
		}
		i += max(w, 1)
	}
	if depth > 0 {
		out = append(out, group{start, len(s), open, 0})
	}
	return out
}
