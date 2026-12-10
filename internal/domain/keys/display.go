package keys

import (
	"slices"
	"strings"
)

// WithoutFeats is a title (a track's or a release's) without its feat. parts, the parts Track strips for crediting:
// the form a guest sees, so a title never names an artist the credit leaves out (ADR-0012 amendment). The submitted spelling is kept
// where it can be: the parts are blanked in the raw title and the spaces around them collapsed; only when the raw
// title hides a part the cleaned one shows (a format character or a non-ASCII space next to "feat.") is the result
// the cleaned title's. A title without feat. parts, or one that would be left blank, is returned as is.
func WithoutFeats(title string) string {
	cleaned := clean(title)
	b, want := blankFeats(cleaned)
	if len(want) == 0 {
		return title
	}
	if raw, got := blankFeats(title); slices.EqualFunc(got, want, func(r, c string) bool { return clean(r) == c }) {
		b = raw
	}
	out := strings.Join(strings.Fields(string(b)), " ")
	if Fold(out) == "" {
		return title
	}
	return out
}
