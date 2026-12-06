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
// joiner, byte order mark, soft hyphen, bidi marks) dropped, NFC, lower case, trimmed, internal whitespace collapsed
// to one space. Diacritics are kept ("Björk" ≠ "Bjork").
func Fold(s string) string {
	return lower(clean(s))
}

// clean is format characters dropped, NFC, trimmed and whitespace-collapsed, case kept. Title keys match tags on it
// and lower-case only the remainder, so names parsed out of a title keep their spelling.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(norm.NFC.String(s), unicode.IsSpace), " ")
}

// lower lower-cases s, maps final sigma to sigma (as case folding does: "ΣΊΣΥΦΟΣ" and "Σίσυφος" are one word) and
// re-normalizes, because lower-casing can leave a string that is not NFC.
func lower(s string) string {
	return norm.NFC.String(strings.ReplaceAll(strings.ToLower(s), "ς", "σ"))
}
