package keys

import "strings"

var (
	isLabel = oneOf("deluxe", "expanded", "remaster", "remastered", "anniversary", "special", "collector's",
		"collectors", "complete", "ultimate", "bonus")
	isLabelFiller = oneOf("super", "edition", "version", "track", "tracks", "year", "years")
)

// Release derives the release title key from the submitted release name (ADR-0009, ADR-0010): the identity fold
// with trailing edition labels and the store type suffix ("EP", "Single") stripped, repeatedly from the end.
func Release(title string) string {
	whole := clean(title)
	key, _ := finish(stripTrailing(whole, isReleaseTag), whole)
	return key
}

// isReleaseTag accepts an edition label (isEditionLabel) or the store type, just "EP" or "Single".
func isReleaseTag(ws []string) bool {
	return len(ws) == 1 && (ws[0] == "ep" || ws[0] == "single") || isEditionLabel(ws)
}

// isEditionLabel accepts a group that is
//   - made of label words, with an optional leading "The" and any of "Super", "Edition", "Version", "Track(s)",
//     a number, a year, an ordinal or "Year(s)" ("(The Deluxe Edition)", "(10th Anniversary Edition)");
//   - or any group of two or more words whose last word is "Edition" ("- The Paradise Edition").
//
// Track titles strip these too (ADR-0010).
func isEditionLabel(ws []string) bool {
	if len(ws) >= 2 && ws[len(ws)-1] == "edition" {
		return true
	}
	if len(ws) > 0 && ws[0] == "the" {
		ws = ws[1:]
	}
	return allIn(ws, func(w string) bool {
		return isLabel(w) || isLabelFiller(w) || isDigits(w) || isOrdinal(w)
	}, isLabel)
}

// isOrdinal accepts "1st", "2nd", "3rd", "10th".
func isOrdinal(w string) bool {
	for _, suf := range []string{"st", "nd", "rd", "th"} {
		if n, ok := strings.CutSuffix(w, suf); ok && isDigits(n) {
			return true
		}
	}
	return false
}
