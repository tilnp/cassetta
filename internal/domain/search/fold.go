// Package search folds text for search only (ADR-0010, ADR-0027). Its fold drops diacritics, so it must never be
// used for identity: match keys come from internal/domain/keys.
package search

import (
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Fold is the identity fold (keys.Fold) with diacritics removed: "Björk" and "Bjork" both become "bjork".
// Letters without a decomposition ("Ø") stay.
func Fold(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, keys.Fold(s))
	if err != nil {
		// The chain only drops runes and normalizes; it has no failure mode on valid input. Fall back to the
		// identity fold rather than lose the text.
		return keys.Fold(s)
	}
	return keys.Fold(out)
}
