package keys

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// featInline starts an unbracketed feat. part: "feat. X", "feat.X", "ft. X" or "featuring X" after a space, or
	// after a closing bracket (a part right after a removed one: "(feat. A)feat. X"). The space "ft." and
	// "featuring" need is checked apart (inlineWord), so that it can start the next part: "ft. ft. X".
	featInline = regexp.MustCompile(`(?i)(?:[ )\]]|）|］)(?:feat\.|ft\.|featuring)`)
	// featLeading starts an unbracketed feat. part at the start of a title, for display only (WithoutFeats,
	// question 32): "feat. X", "feat.X" or "featuring X". Not "ft.", so "Ft. Lauderdale" stays a title; the key
	// ignores it (ADR-0010: an unbracketed part follows a word).
	featLeading = regexp.MustCompile(`(?i)^\s*(?:feat\.|featuring )`)
)

// featWord returns the end of the feat. word that starts a bracketed feat. part, the group's content with its leading
// spaces trimmed, or -1: "feat. X", "feat.X", "feat X", "ft. X" or "featuring X", in any case. Only "feat." may run
// into the name: "ft.X" ("Ft.Worth") and "featuringX" are words. The space after the others is an ASCII one
// (\t, \n, \f, \r or " ", as the regexp `(?i)^(?:feat\.|(?:feat|ft\.|featuring)\s)` reads it). Not a regexp, since
// it runs for every group of a title, and a group may be one of a million.
func featWord(t string) int {
	spaced := func(word string) bool {
		if len(t) <= len(word) || !strings.EqualFold(t[:len(word)], word) {
			return false
		}
		switch t[len(word)] {
		case '\t', '\n', '\f', '\r', ' ':
			return true
		}
		return false
	}
	switch {
	case len(t) >= len("feat.") && strings.EqualFold(t[:len("feat.")], "feat."):
		return len("feat.")
	case spaced("feat"):
		return len("feat ")
	case spaced("ft."):
		return len("ft. ")
	case spaced("featuring"):
		return len("featuring ")
	}
	return -1
}

// stripFeats removes feat. parts from cleaned title s and returns what is left, cleaned, and each part's name in
// title order (cutFeats). "with" is never a feat. (ADR-0010).
func stripFeats(s string) (rest string, feats []string) {
	rest, feats = cutFeats(s, forKey)
	return clean(rest), feats
}

// featMode is what the parser reads a string for: a title's key, the title a guest sees, or an artist name.
type featMode int

const (
	forKey     featMode = iota
	forDisplay          // a leading unbracketed part is one too (question 32)
	forName             // an unbracketed part runs past a title's tails, as the " feat. " separator does (ADR-0008)
)

// cutFeats returns s without its feat. parts and the dashes they leave dangling (render), and each part's name in
// title order. It works on any string, cleaned or not (WithoutFeats keeps the submitted spelling). The parts (ADR-0010,
// amendments of 2026-12-20):
//   - a bracket group at any depth whose content starts with a feat. word (featWord); one never closed runs to the
//     end of s;
//   - an unbracketed part at any depth (featInline), which runs to the next bracket, opening or closing, the next
//     dashed tail or the end of s; forName, only to the next closing bracket or the end of s, since an artist name
//     has no tails: "Alpha ft. Hush (Live)" names "Hush (Live)";
//   - forDisplay (never for a key), a featLeading part at the start, which runs like an unbracketed one.
//
// An unbracketed part whose name is a bracket group ("feat. (X)") takes that group, and a name that is one whole
// group loses its brackets: "X". A part that names nobody is no part. Parts nest: one inside another is removed with
// it and named on its own, so "(feat. A (feat. B))" names A and B, and no name holds another part. A part's name is
// the text it holds outside its own parts, trimmed, the spaces around them as render leaves them. The work is linear
// in len(s).
func cutFeats(s string, mode featMode) (rest string, feats []string) {
	type cand struct {
		from, to, nameFrom, nameTo int
		wordFrom                   int // where its feat. word starts; the word ends at nameFrom
		unbracketed                bool
	}
	var cands []cand
	gs := groups(s)
	opens := func(i int) (group, bool) { return gs.at(i) } // the group whose opening bracket is at s[i]
	for k := range gs.list {
		g := gs.get(k)
		content := s[g.from+g.open : g.to-g.close]
		trimmed := strings.TrimLeft(content, " \t\n\v\f\r\u00a0")
		start := g.from + g.open + len(content) - len(trimmed)
		if end := featWord(trimmed); end >= 0 {
			cands = append(cands, cand{g.from, g.to, start + end, g.to - g.close, start, false})
		}
	}
	stop := stops(s)
	enclosing := gs.enclosing() // forName: where the group an unbracketed part is in ends
	if m := featLeading.FindStringIndex(s); mode == forDisplay && m != nil {
		cands = append(cands, cand{m[0], stop[m[1]], m[1], stop[m[1]], m[0], true})
	}
	for _, m := range featInline.FindAllStringIndex(s, -1) {
		word := m[0] + 1 // after the space
		if _, w := bracketAt(s, m[0]); w > 0 {
			m[0] += w // the closing bracket stays
			word = m[0]
		}
		if m[1]-word != len("feat.") && (m[1] == len(s) || s[m[1]] != ' ') {
			continue // "ft." and "featuring" need a space: "Ft.Worth"
		}
		end := stop[m[1]]
		if mode == forName {
			end = enclosing(m[1])
		}
		cands = append(cands, cand{m[0], end, m[1], end, word, true})
	}
	slices.SortStableFunc(cands, func(x, y cand) int { return x.from - y.from })
	// The parts as a tree, in title order: stack holds the parts that contain the current one, innermost last.
	type node struct {
		from, to, nameFrom, nameTo int
		wordEnd                    int // where its feat. word ends
		unbracketed                bool
		children                   []int // the parts directly inside it, by index
	}
	var nodes []node
	var stack []int
	var top []int // the outermost parts
	trimEnd := spaceTrimmedEnds(s)
	for _, c := range cands {
		for len(stack) > 0 && nodes[stack[len(stack)-1]].to <= c.from {
			stack = stack[:len(stack)-1]
		}
		from := c.nameTo - len(strings.TrimLeftFunc(s[c.nameFrom:c.nameTo], unicode.IsSpace))
		to := max(from, trimEnd[c.nameTo])
		stopped := c.to // where an unbracketed part stopped, before it takes a group
		if g, ok := opens(c.to); ok && from == to && c.unbracketed {
			c.to, from, to = g.to, g.from, g.to // "feat. (X)": the part takes the group
		}
		if g, ok := opens(from); ok && g.to == to {
			inner := g.to - g.close // a name that is one whole group names what the group holds
			if inner-len(strings.TrimLeftFunc(s[g.from+g.open:inner], unicode.IsSpace)) >= trimEnd[inner] {
				continue
			}
		}
		if from == to {
			continue // names nobody
		}
		if p := len(stack) - 1; p >= 0 && c.wordFrom < nodes[stack[p]].wordEnd {
			continue // the same feat. word, which the part it starts in matched already: "( feat. X )", "  feat. X"
		}
		// A part that took a group past the end of the unbracketed parts it is in, which stopped at that group's
		// bracket, ends them with it: "feat. A feat. (X)" is one part, A, holding another, X. Any other part that
		// runs past the one it starts in isn't inside it, and is no part.
		q := len(stack) - 1
		for q >= 0 && nodes[stack[q]].to < c.to && nodes[stack[q]].unbracketed && nodes[stack[q]].to == stopped {
			q--
		}
		if q >= 0 && nodes[stack[q]].to < c.to {
			continue
		}
		for _, k := range stack[q+1:] {
			nodes[k].to, nodes[k].nameTo = c.to, c.to
		}
		if len(stack) > 0 {
			parent := &nodes[stack[len(stack)-1]]
			parent.children = append(parent.children, len(nodes))
		} else {
			top = append(top, len(nodes))
		}
		stack = append(stack, len(nodes))
		nodes = append(nodes, node{c.from, c.to, from, to, c.nameFrom, c.unbracketed, nil})
	}
	if len(top) == 0 {
		return s, nil
	}
	span := func(k int) [2]int { return [2]int{nodes[k].from, nodes[k].to} }
	spans := func(ks []int) [][2]int {
		out := make([][2]int, len(ks))
		for i, k := range ks {
			out[i] = span(k)
		}
		return out
	}
	for _, n := range nodes {
		from, to := n.nameFrom, n.nameTo
		if g, ok := opens(from); ok && g.to == to && (len(n.children) == 0 || span(n.children[0]) != [2]int{from, to}) {
			from, to = g.from+g.open, g.to-g.close // a name that is one whole group, not a part: "(X)" is "X"
		}
		if name := renderHoles(s, from, to, spans(n.children)); name != "" {
			feats = append(feats, name)
		}
	}
	topSpans := spans(top)
	removed := make([]bool, len(s))
	for _, sp := range topSpans {
		for i := sp[0]; i < sp[1]; i++ {
			removed[i] = true
		}
	}
	dropAdjacentDashes(s, removed, topSpans)
	return render(s, removed), feats
}

// spaceTrimmedEnds returns, for each index i of s (and len(s)), the end of the last rune before i that isn't white
// space, or 0: s[from:i] without its trailing white space ends at max(from, it).
func spaceTrimmedEnds(s string) []int {
	ends := make([]int, len(s)+1)
	end := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		for j := i; j < i+size; j++ {
			ends[j] = end
		}
		if !unicode.IsSpace(r) {
			end = i + size
		}
		i += size
	}
	ends[len(s)] = end
	return ends
}

// renderHoles is s[from:to] without the holes (spans inside it, in order), trimmed: as in render, a hole and the
// spaces around it become one space, or nothing after an opening bracket or before a closing one.
func renderHoles(s string, from, to int, holes [][2]int) string {
	var b strings.Builder
	last, cut := -1, false // last: where the text written so far ends in s
	write := func(i, j int) {
		if cut {
			for i < j && s[i] == ' ' {
				i++
			}
		}
		if i >= j { // a hole can run past a trimmed name's end, over its trailing spaces
			return
		}
		if cut && last >= 0 && !opensBefore(s, last) && !closesAt(s, i) {
			b.WriteByte(' ')
		}
		b.WriteString(s[i:j])
		last, cut = j, false
	}
	at := from
	for _, h := range holes {
		end := h[0]
		for end > at && s[end-1] == ' ' {
			end--
		}
		write(at, end)
		at, cut = h[1], true
	}
	write(at, to)
	return strings.TrimSpace(b.String())
}

// render is s without its removed bytes. Each run of spaces and removed bytes that holds a removed one becomes one
// space, or nothing at either end of s, after an opening bracket or before a closing one: "Song(feat. X)Remix" is
// "Song Remix", "Song (Remix feat. X)" is "Song (Remix)". Other spaces stay as they are.
func render(s string, removed []bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		j, cut := i, false
		for j < len(s) && (removed[j] || s[j] == ' ') {
			cut = cut || removed[j]
			j++
		}
		switch {
		case j == i:
			b.WriteByte(s[i])
			j++
		case !cut:
			b.WriteString(s[i:j])
		case i > 0 && j < len(s) && !opensBefore(s, i) && !closesAt(s, j):
			b.WriteByte(' ')
		}
		i = j
	}
	return b.String()
}

// opensBefore reports whether an opening bracket ends just before s[i].
func opensBefore(s string, i int) bool {
	for _, o := range []string{"(", "[", "（", "［"} {
		if strings.HasSuffix(s[:i], o) {
			return true
		}
	}
	return false
}

// closesAt reports whether a closing bracket starts at s[i].
func closesAt(s string, i int) bool {
	kind, _ := bracketAt(s, i)
	return kind == closing
}

// dropAdjacentDashes removes the dash separator a removed part (spans, sorted, already removed) left dangling: the
// dash just before the part when the part ended the title or another dash follows it ("Song - (feat. X)", "Song -
// (feat. X) - Remix"), or the dash just after a leading part ("(feat. X) - Song"). A part is leading when only
// removed text precedes it, parts and the dashes they took, so the dash after each of several leading parts goes:
// "(feat. X) - (feat. Y) - Song" is "Song" (ADR-0010 amendment of 2026-12-20). Dashes elsewhere are the title's
// own. The work stays linear: the bytes before the current part that are kept are a stack, a removed dash popped.
func dropAdjacentDashes(s string, removed []bool, spans [][2]int) {
	n := len(s)
	gap := func(i int) bool { return removed[i] || s[i] == ' ' }
	next := make([]int, n+1) // next[i]: the first index at or after i that is no gap, or n
	next[n] = n
	for i := n - 1; i >= 0; i-- {
		next[i] = next[i+1]
		if !gap(i) {
			next[i] = i
		}
	}
	// dashEnding returns the start of a dash word whose last byte is at i.
	dashEnding := func(i int) (int, bool) {
		for _, d := range []string{"-", "–", "—"} {
			start := i + 1 - len(d)
			if start >= 0 && s[start:i+1] == d && (start == 0 || gap(start-1)) {
				return start, true
			}
		}
		return 0, false
	}
	// dashStarting returns the end of a dash word that starts at i.
	dashStarting := func(i int) (int, bool) {
		for _, d := range []string{"-", "–", "—"} {
			end := i + len(d)
			if end <= n && s[i:end] == d && (end == n || gap(end)) {
				return end, true
			}
		}
		return 0, false
	}
	remove := func(from, to int) {
		for i := from; i < to; i++ {
			removed[i] = true
		}
	}
	var kept []int // the bytes before the current part that are no gap, in order
	at := 0
	for _, sp := range spans {
		for ; at < sp[0]; at++ {
			if !gap(at) {
				kept = append(kept, at)
			}
		}
		at = sp[1]
		// What follows the part. It can be a dash an earlier leading part removed ("(feat. X)(feat. Y) - Song"): then
		// this part is leading too, and removing that dash again changes nothing.
		r := next[sp[1]]
		_, rightDash := dashStarting(r)
		if len(kept) == 0 {
			if end, ok := dashStarting(r); ok {
				remove(r, end)
			}
			continue
		}
		l := kept[len(kept)-1]
		if start, ok := dashEnding(l); ok && (r == n || rightDash) {
			remove(start, l+1)
			for len(kept) > 0 && kept[len(kept)-1] >= start {
				kept = kept[:len(kept)-1]
			}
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

// stops returns, for each index i of s (and len(s)), the first index ≥ i where an unbracketed feat. part ends: a
// bracket, opening or closing, or a dash separator, else len(s).
func stops(s string) []int {
	st := make([]int, len(s)+1)
	st[len(s)] = len(s)
	for i := len(s) - 1; i >= 0; i-- {
		st[i] = st[i+1]
		if kind, _ := bracketAt(s, i); kind != 0 {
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

// groupList holds s's bracket groups compactly, ordered by their opening bracket: a title may hold a million groups
// (a 1 MiB line of brackets), and the parser's memory stays a small multiple of the title's (ADR-0018).
type groupList struct {
	s    string
	list []packedGroup
}

// packedGroup is a group in 24 bytes: its brackets' widths are read from s.
type packedGroup struct {
	from, to int
	closed   bool
}

func (gs groupList) get(k int) group {
	g := gs.list[k]
	_, open := bracketAt(gs.s, g.from)
	closeWidth := 0
	if g.closed {
		closeWidth = 1
		if c := gs.s[g.to-1]; c != ')' && c != ']' {
			closeWidth = len("）") // fullwidth
		}
	}
	return group{g.from, g.to, open, closeWidth}
}

// enclosing returns a function that gives, for positions asked in increasing order, where the innermost group holding
// s[i] ends, its closing bracket excluded, or len(s) when none holds it. One sweep over the groups, so the work stays
// linear.
func (gs groupList) enclosing() func(i int) int {
	var stack []int // by index
	next := 0
	end := func(k int) int { g := gs.get(k); return g.to - g.close }
	return func(i int) int {
		for ; next < len(gs.list) && gs.list[next].from < i; next++ {
			for len(stack) > 0 && end(stack[len(stack)-1]) <= gs.list[next].from {
				stack = stack[:len(stack)-1] // ended before this one opens
			}
			stack = append(stack, next)
		}
		for len(stack) > 0 && end(stack[len(stack)-1]) <= i {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			return len(gs.s)
		}
		return end(stack[len(stack)-1])
	}
}

// at returns the group whose opening bracket is at s[i], if any.
func (gs groupList) at(i int) (group, bool) {
	k, ok := slices.BinarySearchFunc(gs.list, i, func(g packedGroup, i int) int { return g.from - i })
	if !ok {
		return group{}, false
	}
	return gs.get(k), true
}

// groups returns s's bracket groups at any depth, ordered by their opening bracket. A closing bracket closes the
// innermost open group, of either kind; one with no group open closes nothing. A group never closed runs to the end
// of s.
func groups(s string) groupList {
	n := 0 // the opening brackets, so the lists are allocated once
	for i := 0; i < len(s); {
		kind, w := bracketAt(s, i)
		if kind == opening {
			n++
		}
		i += max(w, 1)
	}
	if n == 0 {
		return groupList{s: s}
	}
	out := make([]packedGroup, 0, n)
	open := make([]int, 0, n) // the groups still open, innermost last, by their index in out
	for i := 0; i < len(s); {
		kind, w := bracketAt(s, i)
		switch kind {
		case opening:
			open = append(open, len(out))
			out = append(out, packedGroup{from: i, to: len(s)})
		case closing:
			if n := len(open); n > 0 {
				g := &out[open[n-1]]
				open = open[:n-1]
				g.to, g.closed = i+w, true
			}
		}
		i += max(w, 1)
	}
	return groupList{s, out}
}
