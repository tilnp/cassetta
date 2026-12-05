package keys

// TrackTitle is a track title's match key and the feat. parts stripped from it.
type TrackTitle struct {
	Key   string   // scoped to the primary artist by the caller (ADR-0009)
	Feats []string // raw text of each stripped feat. part, in title order; credits splits it into names
}

var (
	isRemasterWord = oneOf("remaster", "remastered", "digital", "digitally", "version")
	isRemaster     = oneOf("remaster", "remastered")
	isBonusWord    = oneOf("bonus", "track")
	isBonus        = oneOf("bonus")
)

// Track derives the track title key (ADR-0010): the identity fold with trailing remaster and bonus-track tags
// stripped. Live, acoustic, remix, edit, demo and version tags stay: they are different performances or mixes.
func Track(title string) TrackTitle {
	whole := clean(title)
	s := stripTrailing(whole, isTrackTag)
	key, _ := finish(s, whole)
	return TrackTitle{Key: key}
}

// isTrackTag accepts a group made only of remaster words (Remaster(ed), Digital(ly), Version, a year), or only of
// "Bonus" and "Track".
func isTrackTag(ws []string) bool {
	return allIn(ws, func(w string) bool { return isRemasterWord(w) || isYear(w) }, isRemaster) ||
		allIn(ws, isBonusWord, isBonus)
}
