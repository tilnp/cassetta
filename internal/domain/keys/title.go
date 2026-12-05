package keys

import (
	"strings"
	"unicode"
)

// A tag group is a bracketed part ("(…)" or "[…]") or a dashed tail (" - …", also en and em dash). Tags are matched
// on cleaned text (NFC, trimmed, whitespace collapsed, case kept) and compared through lower-cased words.

// dashes separate a dashed tail; each needs a space on both sides.
var dashes = []string{" - ", " – ", " — "}

// trailingGroup splits s into what comes before its last group and that group's content. ok is false when s ends in
// neither a bracket group nor a dashed tail (cut only outside brackets), or the brackets don't balance.
func trailingGroup(s string) (rest, content string, ok bool) {
	if strings.HasSuffix(s, ")") || strings.HasSuffix(s, "]") {
		open := matchingOpen(s)
		if open < 0 {
			return "", "", false
		}
		rest = strings.TrimRight(s[:open], " ")
		for _, d := range dashes { // a dash before the group belongs to it: "Song - (Remastered)"
			if d = strings.TrimSpace(d); rest == d {
				rest = ""
			} else if r, ok := strings.CutSuffix(rest, " "+d); ok {
				rest = strings.TrimRight(r, " ")
			}
		}
		return rest, s[open+1 : len(s)-1], true
	}
	at, width := lastTopDash(s)
	if at < 0 {
		return "", "", false
	}
	return s[:at], s[at+width:], true
}

// lastTopDash returns the index and width of the last dash separator outside brackets, or -1. It scans back from
// the end, so its cost is the length of the tail it returns, which keeps repeated stripping linear. Brackets are
// balanced from the end: an unclosed "(" earlier in the title doesn't hide a dash after it.
func lastTopDash(s string) (at, width int) {
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')', ']':
			depth++
		case '(', '[':
			depth = max(0, depth-1)
		case ' ':
			if depth > 0 {
				continue
			}
			for _, d := range dashes {
				if strings.HasPrefix(s[i:], d) {
					return i, len(d)
				}
			}
		}
	}
	return -1, 0
}

// matchingOpen returns the index of the bracket that opens the group closed by s's last byte, or -1. Round and
// square brackets nest together.
func matchingOpen(s string) int {
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')', ']':
			depth++
		case '(', '[':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// stripTrailing removes trailing groups while drop accepts their words.
func stripTrailing(s string, drop func(words []string) bool) string {
	for {
		rest, content, ok := trailingGroup(s)
		if !ok || !drop(words(content)) {
			return s
		}
		s = rest
	}
}

// words lower-cases a group's content and splits it into words. Nested brackets, commas, colons and semicolons
// separate words; other punctuation stays, so "re-recorded" and "/" are words of their own. Curly apostrophes
// become straight.
func words(content string) []string {
	content = strings.ReplaceAll(lower(content), "’", "'")
	return strings.FieldsFunc(content, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("()[],:;", r)
	})
}

// allIn reports whether every word passes in and at least one passes must.
func allIn(ws []string, in, must func(string) bool) bool {
	found := false
	for _, w := range ws {
		if !in(w) {
			return false
		}
		found = found || must(w)
	}
	return found
}

func isYear(w string) bool {
	return len(w) == 4 && isDigits(w) && (w[:2] == "19" || w[:2] == "20")
}

func isDigits(w string) bool {
	return w != "" && strings.IndexFunc(w, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

func oneOf(set ...string) func(string) bool {
	return func(w string) bool {
		for _, s := range set {
			if w == s {
				return true
			}
		}
		return false
	}
}

// finish lower-cases what is left of a title, or falls back to the whole title when stripping left nothing.
func finish(stripped, whole string) (key string, fellBack bool) {
	if k := Fold(stripped); k != "" {
		return k, false
	}
	return Fold(whole), true
}
