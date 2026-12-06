// Package keys derives every identity key of the catalog (ADR-0007, ADR-0010). Nothing else may fold, lower-case
// or normalize text for identity: a lint test in internal/archtest enforces it. Any change to the output of this
// package bumps Version and goes through the rebuild path (ADR-0028).
package keys

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Fold is the identity fold: invisible format characters (Unicode category Cf: zero-width space and joiners, word
// joiner, byte order mark, soft hyphen, bidi marks) dropped, hyphen, dash, apostrophe and quote variants mapped to ASCII, NFC, lower case, trimmed, internal whitespace collapsed
// to one space. Diacritics are kept ("Björk" ≠ "Bjork").
func Fold(s string) string {
	return lower(clean(s))
}

// clean is format characters dropped, dash, apostrophe and quote variants mapped to ASCII, NFC, trimmed and whitespace-collapsed, case kept. Title keys match tags on it
// and lower-case only the remainder, so names parsed out of a title keep their spelling.
func clean(s string) string {
	// Format characters go before NFC (a joiner between a letter and its mark blocks composition), the ASCII
	// mapping after it (NFC turns U+1FEF into "`").
	s = norm.NFC.String(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s))
	s = strings.Map(func(r rune) rune {
		switch {
		case isDashVariant(r):
			return '-'
		case isApostropheVariant(r):
			return '\''
		case isQuoteVariant(r):
			return '"'
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

// lower lower-cases s, maps final sigma to sigma (as case folding does: "ΣΊΣΥΦΟΣ" and "Σίσυφος" are one word) and
// re-normalizes, because lower-casing can leave a string that is not NFC.
func lower(s string) string {
	return norm.NFC.String(strings.ReplaceAll(strings.ToLower(s), "ς", "σ"))
}

// isDashVariant accepts the hyphens and dashes that key as "-": U+2010–U+2015 (hyphen, non-breaking hyphen, figure,
// en, em dash, horizontal bar), U+2212 minus, U+FE58 small em dash, U+FE63 small hyphen-minus, U+FF0D fullwidth
// hyphen-minus.
func isDashVariant(r rune) bool {
	return r >= 0x2010 && r <= 0x2015 || r == 0x2212 || r == 0xFE58 || r == 0xFE63 || r == 0xFF0D
}

// isApostropheVariant accepts the characters that key as "'": U+2019 and U+2018 (right and left single quotation
// mark), U+02BC (modifier letter apostrophe), U+2032 (prime) and the grave accent "`".
func isApostropheVariant(r rune) bool {
	return r == 0x2019 || r == 0x2018 || r == 0x02BC || r == 0x2032 || r == '`'
}

// isQuoteVariant accepts the characters that key as '"': U+201C and U+201D (left and right double quotation mark),
// U+201E (double low-9 quotation mark) and U+2033 (double prime).
func isQuoteVariant(r rune) bool {
	return r == 0x201C || r == 0x201D || r == 0x201E || r == 0x2033
}
