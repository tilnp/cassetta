package keys

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// featLeading starts an unbracketed feat. part at the start of a title, for display only (WithoutFeats, question
// 32): "feat. X", "feat.X" or "featuring X". Not "ft.", so "Ft. Lauderdale" stays a title; the key ignores it
// (ADR-0010: an unbracketed part follows a word).
var featLeading = regexp.MustCompile(`(?i)^\s*(?:feat\.|featuring )`)

// featInline returns where each unbracketed feat. part may start, in order: [i, j) holds a space or a closing
// bracket of any kind (a part right after a removed one: "(feat. A)feat. X"), then "feat.", "ft." or "featuring" in
// any case, as the regexp `(?i)(?:[ )\]]|）|］|】|〕)(?:feat\.|ft\.|featuring)` finds them. The space "ft." and "featuring" need is
// checked apart, so that it can start the next part: "ft. ft. X". Not a regexp: a title may hold a hundred thousand.
func featInline(s string) [][2]int {
	// Counted first, so the list is allocated once: a title may hold a quarter of a million (" ft." × 2^18).
	n := 0
	scanInline(s, func(int, int) { n++ })
	out := make([][2]int, 0, n)
	scanInline(s, func(from, to int) { out = append(out, [2]int{from, to}) })
	return out
}

// scanInline calls found with each of featInline's matches, in order.
func scanInline(s string, found func(from, to int)) {
	for i := 0; i < len(s); {
		w := 0
		if s[i] == ' ' {
			w = 1
		} else if kind, width := bracketAt(s, i); kind == closing {
			w = width
		}
		if w > 0 {
			if n := inlineWord(s[i+w:]); n > 0 {
				found(i, i+w+n)
				i += w + n
				continue
			}
		}
		i++
	}
}

// inlineWord returns the length of the word an unbracketed feat. part starts with at the start of t, "feat.", "ft."
// or "featuring" in any case, or 0. Whether "ft." and "featuring" have their space is checked apart.
func inlineWord(t string) int {
	for _, word := range []string{"feat.", "ft.", "featuring"} {
		if len(t) >= len(word) && strings.EqualFold(t[:len(word)], word) {
			return len(word)
		}
	}
	return 0
}

// runsIntoAWord reports whether the feat. word s[from:to] is "feat.", which may run into the name, and another feat.
// word starts right after it: "feat.feat.X" is a part naming a part naming X, as "feat. feat. X" is. It returns
// where that word ends.
func runsIntoAWord(s string, from, to int) (int, bool) {
	if to-from != len("feat.") || !strings.EqualFold(s[from:to], "feat.") {
		return 0, false
	}
	n := inlineWord(s[to:])
	if n == 0 || n != len("feat.") && (to+n == len(s) || s[to+n] != ' ') {
		return 0, false // "ft." and "featuring" need a space
	}
	return to + n, true
}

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
	if len(s) >= math.MaxInt32 {
		return s, nil // never: an import line is at most 1 MiB (ADR-0018); offsets are kept in 4 bytes
	}
	// Offsets are int32 (off) and every list is allocated once, so a title of a million brackets or parts keeps the
	// parser's memory a small multiple of its length (ADR-0018).
	type cand struct {
		from, to, nameFrom, nameTo int32
		wordFrom                   int32 // where its feat. word starts; the word ends at nameFrom
		unbracketed                bool
	}
	gs := groups(s)
	opens := func(i int) (group, bool) { return gs.at(i) } // the group whose opening bracket is at s[i]
	// featGroup returns where a group's trimmed content and its feat. word start, and where the word ends, if it is a
	// bracketed part.
	featGroup := func(g group) (start, end int, ok bool) {
		content := s[g.from+g.open : g.to-g.close]
		trimmed := strings.TrimLeft(content, " \t\n\v\f\r\u00a0")
		start = g.from + g.open + len(content) - len(trimmed)
		if e := featWord(trimmed); e >= 0 {
			return start, start + e, true
		}
		return 0, 0, false
	}
	n := 0
	for k := range gs.list {
		if _, _, ok := featGroup(gs.get(k)); ok {
			n++
		}
	}
	// The unbracketed parts' starts: where the part starts, its feat. word and its name.
	type start struct{ from, word, name int }
	inline := featInline(s)
	starts := make([]start, 0, len(inline))
	for _, m := range inline {
		word := m[0] + 1 // after the space
		if _, w := bracketAt(s, m[0]); w > 0 {
			m[0] += w // the closing bracket stays
			word = m[0]
		}
		if m[1]-word != len("feat.") && (m[1] == len(s) || s[m[1]] != ' ') {
			continue // "ft." and "featuring" need a space: "Ft.Worth"
		}
		starts = append(starts, start{m[0], word, m[1]})
	}
	own := len(starts) // the chained starts follow
	var leading []int
	if mode == forDisplay { // only a guest's title has one; a name's parts each run the parser
		leading = featLeading.FindStringIndex(s)
	}
	// A word run into another starts a part there too ("feat.feat.X"), which may run into the next. They are
	// counted first, so each list is allocated once.
	chains := func(found func(start)) {
		follow := func(from, to int) {
			for {
				end, ok := runsIntoAWord(s, from, to)
				if !ok {
					return
				}
				found(start{to, to, end})
				from, to = to, end
			}
		}
		for k := range gs.list {
			if start, end, ok := featGroup(gs.get(k)); ok {
				follow(start, end)
			}
		}
		if leading != nil {
			follow(leading[1]-len("feat."), leading[1])
		}
		// A start whose word a bracketed or the leading part begins with ("( feat.feat.X") has its chain already.
		k := 0
		for _, st := range starts[:own:own] {
			same := leading != nil && st.word == leading[1]-len("feat.") && st.name == leading[1]
			for ; !same && k < len(gs.list); k++ {
				start, end, ok := featGroup(gs.get(k))
				if ok && start >= st.word {
					same = start == st.word && end == st.name
					break
				}
			}
			if !same {
				follow(st.word, st.name)
			}
		}
	}
	chained := 0
	chains(func(start) { chained++ })
	if chained > 0 {
		starts = slices.Grow(starts, chained)
		chains(func(st start) { starts = append(starts, st) })
		slices.SortFunc(starts, func(x, y start) int { return x.from - y.from })
	}
	cands := make([]cand, 0, n+len(starts)+1)
	for k := range gs.list {
		g := gs.get(k)
		if start, end, ok := featGroup(g); ok {
			cands = append(cands, cand{off(g.from), off(g.to), off(end), off(g.to - g.close), off(start), false})
		}
	}
	stop := stops(s)
	enclosing := gs.enclosing() // forName: where the group an unbracketed part is in ends
	if leading != nil {
		cands = append(cands, cand{off(leading[0]), stop[leading[1]], off(leading[1]), stop[leading[1]], off(leading[0]), true})
	}
	// Inside a bracketed part all is names, so an unbracketed part there ends as in an artist name, at the end of its
	// group, not at a title's tail: "(feat. Hidden ft. Other (Live))" names Hidden and "Other (Live)". So does one
	// inside a group a part takes as its name ("feat. (Hidden ft. Other (Live))"). The bracketed parts come first in
	// cands, by their opening bracket; they and the taken groups nest or are apart, so a start is inside one when one
	// that opened before it ends after it.
	bracketed := cands[:n]
	next, reach := 0, 0
	for _, st := range starts {
		for ; next < len(bracketed) && int(bracketed[next].from) < st.word; next++ {
			reach = max(reach, int(bracketed[next].to))
		}
		end := stop[st.name]
		if mode == forName || st.word < reach {
			end = off(enclosing(st.name))
		} else if g, ok := opens(int(end)); ok && strings.TrimLeftFunc(s[st.name:end], unicode.IsSpace) == "" {
			reach = max(reach, g.to) // it names nobody before the group, so it takes it (below)
		}
		cands = append(cands, cand{off(st.from), end, off(st.name), end, off(st.word), true})
	}
	slices.SortStableFunc(cands, func(x, y cand) int { return int(x.from) - int(y.from) })
	// The parts as a tree, in title order: stack holds the parts that contain the current one, innermost last.
	type node struct {
		from, to, nameFrom, nameTo int32
		wordEnd                    int32 // where its feat. word ends
		unbracketed                bool
		children                   []int32 // the parts directly inside it, by index
	}
	nodes := make([]node, 0, len(cands))
	stack := make([]int32, 0, len(cands))
	var top []int32 // the outermost parts
	trimEnd := spaceTrimmedEnds(s)
	for _, c := range cands {
		for len(stack) > 0 && nodes[stack[len(stack)-1]].to <= c.from {
			stack = stack[:len(stack)-1]
		}
		cTo, nameFrom, nameTo := int(c.to), int(c.nameFrom), int(c.nameTo)
		from := nameTo - len(strings.TrimLeftFunc(s[nameFrom:nameTo], unicode.IsSpace))
		to := max(from, int(trimEnd[nameTo]))
		stopped := cTo // where an unbracketed part stopped, before it takes a group
		if g, ok := opens(cTo); ok && from == to && c.unbracketed {
			cTo, from, to = g.to, g.from, g.to // "feat. (X)": the part takes the group
		}
		if g, ok := opens(from); ok && g.to == to {
			inner := g.to - g.close // a name that is one whole group names what the group holds
			if inner-len(strings.TrimLeftFunc(s[g.from+g.open:inner], unicode.IsSpace)) >= int(trimEnd[inner]) {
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
		to32 := off(cTo)
		q := len(stack) - 1
		for q >= 0 && nodes[stack[q]].to < to32 && nodes[stack[q]].unbracketed && int(nodes[stack[q]].to) == stopped {
			q--
		}
		if q >= 0 && nodes[stack[q]].to < to32 {
			continue
		}
		for _, k := range stack[q+1:] {
			nodes[k].to, nodes[k].nameTo = to32, to32
		}
		k := off(len(nodes))
		if len(stack) > 0 {
			parent := &nodes[stack[len(stack)-1]]
			parent.children = append(parent.children, k)
		} else {
			top = append(top, k)
		}
		stack = append(stack, k)
		nodes = append(nodes, node{c.from, to32, off(from), off(to), c.nameFrom, c.unbracketed, nil})
	}
	if len(top) == 0 {
		return s, nil
	}
	span := func(k int32) [2]int { return [2]int{int(nodes[k].from), int(nodes[k].to)} }
	spans := func(ks []int32) [][2]int {
		out := make([][2]int, len(ks))
		for i, k := range ks {
			out[i] = span(k)
		}
		return out
	}
	feats = make([]string, 0, len(nodes))
	for _, n := range nodes {
		from, to := int(n.nameFrom), int(n.nameTo)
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
	took := dropCommas(s, removed, topSpans, gs, mode)
	dropAdjacentDashes(s, removed, topSpans, took)
	return render(s, removed), feats
}

// off is an offset into a string cutFeats reads, which it keeps below math.MaxInt32.
func off(i int) int32 {
	if i < 0 || i > math.MaxInt32 {
		return math.MaxInt32 // never: cutFeats reads no longer string
	}
	return int32(i)
}

// spaceTrimmedEnds returns, for each index i of s (and len(s)), the end of the last rune before i that isn't white
// space, or 0: s[from:i] without its trailing white space ends at max(from, it).
func spaceTrimmedEnds(s string) []int32 {
	ends := make([]int32, len(s)+1)
	end := int32(0)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		for j := i; j < i+size; j++ {
			ends[j] = end
		}
		if !unicode.IsSpace(r) {
			end = off(i + size)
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
	if i > 0 && (s[i-1] == '(' || s[i-1] == '[') {
		return true
	}
	for _, b := range wideBrackets {
		if strings.HasSuffix(s[:i], b[0]) {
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

// dropCommas removes the comma or spaced slash directly before each removed part (spans, sorted, already removed) when
// nothing but the title's tails follows the part in its bracket or in s: "Song, feat. X (Live)" is "Song (Live)", "Song
// (Remix, feat. X)" is "Song (Remix)" (ADR-0010 amendment of 2026-12-24). Tails are bracket groups and a dashed tail; an
// artist name has none (forName), where the comma may separate two artists. One with nothing before it in its bracket or in s stays: a
// title may be "/". It returns which parts took one, as a part takes no second separator. It goes from the last part to the first, so what follows a part has lost its own comma by then: "Song, (feat. X),
// (feat. Y)" is "Song". One sweep over s, so the work is linear.
func dropCommas(s string, removed []bool, spans [][2]int, gs groupList, mode featMode) (took []bool) {
	n := len(s)
	took = make([]bool, len(spans))
	gap := func(i int) bool { return removed[i] || s[i] == ' ' }
	prev := make([]int32, n+1) // prev[i]: the last index before i that is no gap, or -1
	prev[0] = -1
	for i := range n {
		prev[i+1] = prev[i]
		if !gap(i) {
			prev[i+1] = off(i)
		}
	}
	tails := make([]bool, n+1) // tails[i]: from i on, only tails follow, up to the end of the group i is in
	tails[n] = true
	k := len(gs.list) - 1 // the group whose opening bracket the sweep comes to next
	at := len(spans) - 1
	for i := n - 1; i >= 0; i-- {
		for k >= 0 && int(gs.list[k].from) > i {
			k--
		}
		switch kind, _ := bracketAt(s, i); {
		case gap(i):
			tails[i] = tails[i+1]
		case kind == closing:
			tails[i] = true
		case mode == forName:
		case kind == opening:
			tails[i] = tails[gs.list[k].to]
		default:
			tails[i] = startsDash(s, i, gap)
		}
		if at < 0 || i != spans[at][0] {
			continue
		}
		l := int(prev[i])
		if tails[spans[at][1]] && l >= 0 && prev[l] >= 0 && !opensBefore(s, int(prev[l])+1) && (s[l] == ',' || s[l] == '/' && gap(l-1)) {
			removed[l], took[at] = true, true // for parts with nothing between them it is one separator
		}
		at--
	}
	return took
}

// startsDash reports whether a dash with a gap on both sides starts at s[i].
func startsDash(s string, i int, gap func(int) bool) bool {
	for _, d := range []string{"-", "–", "—"} {
		if end := i + len(d); strings.HasPrefix(s[i:], d) && (i == 0 || gap(i-1)) && (end == len(s) || gap(end)) {
			return true
		}
	}
	return false
}

// dropAdjacentDashes removes the dash separator a removed part (spans, sorted, already removed) left dangling: the
// dash just before the part when the part ended the title or a bracket, or another dash follows it ("Song - (feat. X)",
// "Song (Remix - feat. X)", "Song - (feat. X) - Remix"), or the dash just after a leading part ("(feat. X) - Song"). A
// part is leading when only removed text precedes it, parts and the dashes they took, so the dash after each of several
// leading parts goes: "(feat. X) - (feat. Y) - Song" is "Song" (ADR-0010 amendment of 2026-12-20). Dashes elsewhere are
// the title's own. The work stays linear: the bytes before the current part that are kept are a stack, a removed dash
// popped. A part that took a comma or slash (dropCommas) takes no dash before it: "Song -, feat. X" is "Song -".
func dropAdjacentDashes(s string, removed []bool, spans [][2]int, took []bool) {
	n := len(s)
	gap := func(i int) bool { return removed[i] || s[i] == ' ' }
	next := make([]int32, n+1) // next[i]: the first index at or after i that is no gap, or n
	next[n] = off(n)
	for i := n - 1; i >= 0; i-- {
		next[i] = next[i+1]
		if !gap(i) {
			next[i] = off(i)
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
	// kept: the bytes before the current part that are no gap, in order. Sized once by those before the last part
	// (the dashes removed below only make more gaps), so a long title isn't copied as the list grows.
	most, at := 0, 0
	for _, sp := range spans {
		for ; at < sp[0]; at++ {
			if !gap(at) {
				most++
			}
		}
		at = max(at, sp[1])
	}
	kept := make([]int32, 0, most)
	at = 0
	for i, sp := range spans {
		for ; at < sp[0]; at++ {
			if !gap(at) {
				kept = append(kept, off(at))
			}
		}
		at = sp[1]
		// What follows the part. It can be a dash an earlier leading part removed ("(feat. X)(feat. Y) - Song"): then
		// this part is leading too, and removing that dash again changes nothing.
		r := int(next[sp[1]])
		_, rightDash := dashStarting(r)
		if len(kept) == 0 {
			if end, ok := dashStarting(r); ok {
				remove(r, end)
			}
			continue
		}
		l := int(kept[len(kept)-1])
		inBracket := r < n && closesAt(s, r) // the part ended a bracket: "(Remix - feat. X)"
		if start, ok := dashEnding(l); ok && !took[i] && (r == n || rightDash || inBracket) {
			remove(start, l+1)
			for len(kept) > 0 && int(kept[len(kept)-1]) >= start {
				kept = kept[:len(kept)-1]
			}
		}
	}
}

// Brackets, to the feat. parser: round and square, ASCII and wide, all nesting together. Only the parser knows the
// wide ones: tag groups (title.go) are ASCII.
const (
	opening = 1
	closing = -1
)

// wideBrackets are the brackets beyond ASCII, as opening and closing pairs: fullwidth round and square (U+FF08,
// U+FF09, U+FF3B, U+FF3D) and the CJK lenticular and tortoise-shell ones (U+3010, U+3011, U+3014, U+3015; owner
// decision 2026-12-22). Not the corner brackets 「」 and 『』, which are quotation marks. Each is three bytes long and
// starts with 0xE3 or 0xEF (TestWideBracketsAreThreeBytes).
var wideBrackets = [...][2]string{{"（", "）"}, {"［", "］"}, {"【", "】"}, {"〔", "〕"}}

// bracketAt returns whether a bracket starts at s[i] (opening, closing or 0) and its width in bytes.
func bracketAt(s string, i int) (kind, width int) {
	switch s[i] {
	case '(', '[':
		return opening, 1
	case ')', ']':
		return closing, 1
	case 0xE3, 0xEF:
		for _, b := range wideBrackets {
			switch {
			case strings.HasPrefix(s[i:], b[0]):
				return opening, len(b[0])
			case strings.HasPrefix(s[i:], b[1]):
				return closing, len(b[1])
			}
		}
	}
	return 0, 0
}

// stops returns, for each index i of s (and len(s)), the first index ≥ i where an unbracketed feat. part ends: a
// bracket, opening or closing, or a dash separator, else len(s).
func stops(s string) []int32 {
	st := make([]int32, len(s)+1)
	st[len(s)] = off(len(s))
	for i := len(s) - 1; i >= 0; i-- {
		st[i] = st[i+1]
		if kind, _ := bracketAt(s, i); kind != 0 {
			st[i] = off(i)
		}
		for _, d := range dashes {
			if strings.HasPrefix(s[i:], d) {
				st[i] = off(i)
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

// packedGroup is a group in 12 bytes: its brackets' widths are read from s.
type packedGroup struct {
	from, to int32
	closed   bool
}

func (gs groupList) get(k int) group {
	g := gs.list[k]
	from, to := int(g.from), int(g.to)
	_, open := bracketAt(gs.s, from)
	closeWidth := 0
	if g.closed {
		_, closeWidth = utf8.DecodeLastRuneInString(gs.s[:to]) // a bracket is one rune
	}
	return group{from, to, open, closeWidth}
}

// enclosing returns a function that gives, for positions asked in increasing order, where the innermost group holding
// s[i] ends, its closing bracket excluded, or len(s) when none holds it. One sweep over the groups, so the work stays
// linear.
func (gs groupList) enclosing() func(i int) int {
	var stack []int32 // by index; allocated once, when first asked
	next := 0
	end := func(k int32) int { g := gs.get(int(k)); return g.to - g.close }
	return func(i int) int {
		if stack == nil {
			stack = make([]int32, 0, len(gs.list))
		}
		for ; next < len(gs.list) && int(gs.list[next].from) < i; next++ {
			for len(stack) > 0 && end(stack[len(stack)-1]) <= int(gs.list[next].from) {
				stack = stack[:len(stack)-1] // ended before this one opens
			}
			stack = append(stack, off(next))
		}
		for len(stack) > 0 && end(stack[len(stack)-1]) < i { // a group whose closing bracket is at s[i] still holds it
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
	k, ok := slices.BinarySearchFunc(gs.list, i, func(g packedGroup, i int) int { return int(g.from) - i })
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
	open := make([]int32, 0, n) // the groups still open, innermost last, by their index in out
	for i := 0; i < len(s); {
		kind, w := bracketAt(s, i)
		switch kind {
		case opening:
			open = append(open, off(len(out)))
			out = append(out, packedGroup{from: off(i), to: off(len(s))})
		case closing:
			if n := len(open); n > 0 {
				g := &out[open[n-1]]
				open = open[:n-1]
				g.to, g.closed = off(i+w), true
			}
		}
		i += max(w, 1)
	}
	return groupList{s, out}
}
