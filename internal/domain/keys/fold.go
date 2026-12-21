// Package keys derives every identity key of the catalog (ADR-0007, ADR-0010). Nothing else may fold, lower-case
// or normalize text for identity: a lint test in internal/archtest enforces it. Any change to the output of this
// package bumps Version and goes through the rebuild path (ADR-0028).
package keys

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
	s = nfc(strings.Map(func(r rune) rune {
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
	return collapseSpaces(s)
}

// collapseSpaces is s trimmed, each run of white space one ASCII space. Without a list of its words, so a word-heavy
// name costs one copy, and none when s is collapsed already.
func collapseSpaces(s string) string {
	collapsed, space := true, true // a space at the start isn't collapsed
	for _, r := range s {
		if unicode.IsSpace(r) {
			if space || r != ' ' {
				collapsed = false
				break
			}
			space = true
		} else {
			space = false
		}
	}
	if collapsed && !space || s == "" {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	gap := false
	for i := 0; i < len(s); {
		r, w := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			gap = b.Len() > 0
		} else {
			if gap {
				b.WriteByte(' ')
				gap = false
			}
			b.WriteString(s[i : i+w])
		}
		i += w
	}
	return b.String()
}

// lower lower-cases s, maps final sigma to sigma (as case folding does: "ΣΊΣΥΦΟΣ" and "Σίσυφος" are one word) and
// re-normalizes, because lower-casing can leave a string that is not NFC.
func lower(s string) string {
	return nfc(strings.ReplaceAll(strings.ToLower(s), "ς", "σ"))
}

// nfc is NFC that keys canonically equivalent spellings alike (ADR-0010). x/text's NFC follows UAX #15's Stream-Safe
// Text Format: after 30 non-starters in a row it inserts a U+034F, and no reordering crosses it, so two spellings of
// one name with a longer run of combining marks would normalize, and key, apart. When it inserted one (its result
// has more U+034F than s: canonical NFC never adds one), nfc normalizes s's canonical decomposition instead. That is
// one string for every canonically equivalent spelling, so they share the result, inserted U+034F included.
func nfc(s string) string {
	out := norm.NFC.String(s)
	if !strings.Contains(out, graphemeJoiner) || strings.Count(out, graphemeJoiner) == strings.Count(s, graphemeJoiner) {
		return out
	}
	return norm.NFC.String(canonicalDecomposition(s))
}

// graphemeJoiner is U+034F COMBINING GRAPHEME JOINER, what the Stream-Safe Text Format inserts.
const graphemeJoiner = "\u034f"

// canonicalDecomposition is s in NFD, computed without the Stream-Safe Text Format: each character's full canonical
// decomposition on its own (at most 4 code points), then each run of non-starters stably sorted by canonical
// combining class (canonical ordering). A byte that isn't UTF-8 is kept as it is, as a starter.
func canonicalDecomposition(s string) string {
	type unit struct {
		s   string
		ccc uint8
	}
	var us []unit
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		piece := s[i : i+size]
		i += size
		if r == utf8.RuneError && size == 1 {
			us = append(us, unit{s: piece})
			continue
		}
		for _, d := range norm.NFD.String(piece) {
			us = append(us, unit{s: string(d), ccc: norm.NFD.PropertiesString(string(d)).CCC()})
		}
	}
	for i := 0; i < len(us); {
		j := i
		for j < len(us) && us[j].ccc != 0 {
			j++
		}
		slices.SortStableFunc(us[i:j], func(a, b unit) int { return cmp.Compare(a.ccc, b.ccc) })
		i = max(j, i+1)
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, u := range us {
		b.WriteString(u.s)
	}
	return b.String()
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
