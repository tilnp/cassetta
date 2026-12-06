// Package golden holds helpers shared by the golden-table tests. Tests only.
package golden

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Escape writes every character a reader can't see or tell apart in encoded JSON as a \u escape: format
// characters (Unicode category Cf) and dashes other than the ASCII hyphen-minus (category Pd). JSON decodes the
// escapes back, so golden tables stay readable in a diff and hold no raw invisible character.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if !NeedsEscape(r) {
			b.WriteRune(r)
			continue
		}
		if r > 0xFFFF {
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04X\u%04X`, hi, lo)
			continue
		}
		fmt.Fprintf(&b, `\u%04X`, r)
	}
	return b.String()
}

// NeedsEscape reports whether Escape escapes r.
func NeedsEscape(r rune) bool {
	return unicode.Is(unicode.Cf, r) || r != '-' && unicode.Is(unicode.Pd, r)
}
