package keys

// WithoutFeats is a title (a track's or a release's) without its feat. parts, the parts Track strips for crediting: the
// form a guest sees, so a title never names an artist the credit leaves out (ADR-0012 amendment). The submitted
// spelling is kept where it can be (withoutParts). Unlike the key, it also drops a leading unbracketed "feat." or
// "featuring" part (not "ft.": "Ft. Lauderdale"; question 32). A title without feat. parts is returned as is; one that
// is nothing but feat. parts is "": the caller names it (a guest sees "Untitled track", ADR-0012 amendment), since the
// title as stored would name the featured artist.
func WithoutFeats(title string) string {
	rest, feats := withoutParts(title, forDisplay)
	if len(feats) > 0 && Fold(rest) == "" {
		return ""
	}
	return rest
}

// NameFeats splits an artist name's feat. parts off by the parser titles use (ADR-0008 amendment of 2026-12-20): the
// name without them, the submitted spelling kept where it can be (withoutParts), and each part's name in order, as
// Track returns a title's. As in a key, a leading unbracketed part isn't one; an unbracketed part runs to the name's
// end or its group's, not to a title's tails, as the " feat. " separator does. A name that would be left with nothing
// is returned whole, without parts, as a title key falls back to the whole title: only is then true.
func NameFeats(name string) (rest string, feats []string, only bool) {
	rest, feats = withoutParts(name, forName)
	if len(feats) == 0 {
		return name, nil, false
	}
	if Fold(rest) == "" {
		return name, nil, true
	}
	return rest, feats, false
}

// rawSpellingMax is the longest s whose parts withoutParts also cuts from the raw s to keep its spelling: a longer one,
// no real title or name, is shown cleaned, so it is parsed once and its memory stays bounded (ADR-0018; A5 re-review
// pass 6: a 1 MiB title with a format character took 111 MiB, parsed twice).
const rawSpellingMax = 64 << 10

// withoutParts is s without its feat. parts (cutFeats, read for mode) and each part's name, taken
// from the cleaned s. The parts are cut from the raw s and the spaces collapsed; when that differs from the cleaned
// s's result once cleaned (the raw s hides a part behind a format character or a non-ASCII space, or leaves a dash
// variant dangling), or s is longer than rawSpellingMax, the cleaned result is returned. Without parts it is s as is.
func withoutParts(s string, mode featMode) (string, []string) {
	c := clean(s)
	rest, feats := cutFeats(c, mode)
	if len(feats) == 0 {
		return s, nil
	}
	cleaned := collapseSpaces(rest)
	if len(s) > rawSpellingMax {
		return cleaned, feats
	}
	if c == s || collapseSpaces(s) == c {
		// The raw s differs from the cleaned one in its white space at most, which raw's collapse turns back into the
		// cleaned s's: a raw cut that cleans to cleaned is cleaned. Not cut again, so a name ending in a space isn't
		// parsed twice (A5 re-review pass 5).
		return cleaned, feats
	}
	raw, _ := cutFeats(s, mode)
	if raw := collapseSpaces(raw); clean(raw) == cleaned {
		return raw, feats
	}
	return cleaned, feats
}
