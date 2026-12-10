package keys

import "strings"

// WithoutFeats is a title (a track's or a release's) without its feat. parts, the parts Track strips for crediting: the
// form a guest sees, so a title never names an artist the credit leaves out (ADR-0012 amendment). The submitted
// spelling is kept where it can be: the parts are blanked in the raw title and the spaces around them collapsed. When
// that differs from the cleaned title's result once cleaned (the raw title hides a part behind a format character or a
// non-ASCII space, or leaves a dash variant dangling), the cleaned result is returned. Unlike the key, it also drops a
// leading unbracketed "feat." or "featuring" part (not "ft.": "Ft. Lauderdale"; question 32). A title without feat.
// parts is returned as is; one that is nothing but feat. parts is "": the caller names it (a guest sees "Untitled
// track", ADR-0012 amendment), since the title as stored would name the featured artist.
func WithoutFeats(title string) string {
	b, feats := blankFeats(clean(title), true)
	if len(feats) == 0 {
		return title
	}
	cleaned := strings.Join(strings.Fields(string(b)), " ")
	if Fold(cleaned) == "" {
		return ""
	}
	rb, _ := blankFeats(title, true)
	if raw := strings.Join(strings.Fields(string(rb)), " "); clean(raw) == cleaned {
		return raw
	}
	return cleaned
}
