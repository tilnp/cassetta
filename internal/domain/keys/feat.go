package keys

import (
	"regexp"
	"strings"
)

var (
	// featGroup is the content of a bracketed feat. part: "feat. X", "feat X", "ft. X" or "featuring X".
	featGroup = regexp.MustCompile(`(?i)^(?:feat\.?|ft\.|featuring)\s+(\S.*)$`)
	// featInline starts an unbracketed feat. part: " feat. X", " ft. X" or " featuring X".
	featInline = regexp.MustCompile(`(?i) (?:feat\.|ft\.|featuring) `)
)

// stripFeats removes feat. parts from cleaned title s and returns what is left and each part's raw text: every
// top-level bracket group that holds a feat. part, then every top-level unbracketed one, which runs to the end, the
// next dashed tail or the next bracket. "with" is never a feat. (ADR-0010).
func stripFeats(s string) (rest string, feats []string) {
	var b strings.Builder
	last := 0
	for _, g := range topGroups(s) {
		m := featGroup.FindStringSubmatch(s[g[0]+1 : g[1]-1])
		if m == nil {
			continue
		}
		b.WriteString(s[last:g[0]])
		b.WriteByte(' ')
		last = g[1]
		feats = append(feats, strings.TrimSpace(m[1]))
	}
	b.WriteString(s[last:])
	s = clean(b.String())
	for {
		start, end, name, ok := inlineFeat(s)
		if !ok {
			return s, feats
		}
		feats = append(feats, name)
		s = clean(s[:start] + " " + s[end:])
	}
}

// inlineFeat finds the first top-level unbracketed feat. part of s with a non-empty name.
func inlineFeat(s string) (start, end int, name string, ok bool) {
	for _, m := range featInline.FindAllStringIndex(s, -1) {
		if depthAt(s, m[0]) != 0 {
			continue
		}
		end = len(s)
		if i := strings.IndexAny(s[m[1]:], "(["); i >= 0 {
			end = m[1] + i
		}
		for _, d := range dashes {
			if i := strings.Index(s[m[1]:], d); i >= 0 {
				end = min(end, m[1]+i)
			}
		}
		if name = strings.TrimSpace(s[m[1]:end]); name != "" {
			return m[0], end, name, true
		}
	}
	return 0, 0, "", false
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

// depthAt is the bracket depth at byte i of s.
func depthAt(s string, i int) int {
	depth := 0
	for j := 0; j < i; j++ {
		switch s[j] {
		case '(', '[':
			depth++
		case ')', ']':
			depth = max(0, depth-1)
		}
	}
	return depth
}
