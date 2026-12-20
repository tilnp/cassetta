// Package golden holds helpers shared by the golden-table tests. Tests only.
package golden

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Escape writes every character a reader can't see or tell apart in encoded JSON as a \u escape: format
// characters (Unicode category Cf), combining marks (Mn, Me: a decomposed letter looks like the composed one) and
// non-ASCII dashes and quotes (NeedsEscape). JSON decodes the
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

// NeedsEscape reports whether Escape escapes r: a format character, a combining mark, or a non-ASCII dash,
// quotation mark, prime or modifier apostrophe (they look like ASCII "-", "'", '"' and ","). The minus sign (U+2212,
// a math symbol) is one of the dashes the identity fold maps to "-"; U+201A and U+201E open a quotation (Ps) and
// look like a comma and two.
func NeedsEscape(r rune) bool {
	if unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me) {
		return true
	}
	if r < 0x80 {
		return false
	}
	return unicode.In(r, unicode.Pd, unicode.Pi, unicode.Pf) || r == 0x02BC || r == 0x2032 || r == 0x2033 ||
		r == 0x201A || r == 0x201E || r == 0x2212
}
