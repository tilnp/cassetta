package keys

import (
	"slices"
	"strings"
)

// TrackDisplay is a track title without the feat. parts its key strips (Track): the form a guest sees, so a title
// never names an artist the credit leaves out (ADR-0012 amendment). The submitted spelling is kept where it can be:
// the parts are blanked in the raw title and the spaces around them collapsed; only when the raw title hides a part
// the key finds (a format character or a non-ASCII space next to "feat.") is the result the cleaned title's. A title
// without feat. parts, or one that is only a feat. part (its key falls back to the whole title), is returned as is.
func TrackDisplay(title string) string {
	want := Track(title).Feats
	if len(want) == 0 {
		return title
	}
	b, got := blankFeats(title)
	if !slices.EqualFunc(got, want, func(raw, cleaned string) bool { return clean(raw) == cleaned }) {
		b, _ = blankFeats(clean(title))
	}
	return strings.Join(strings.Fields(string(b)), " ")
}
