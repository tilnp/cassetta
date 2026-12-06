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

// Track derives the track title key (ADR-0010): the identity fold with feat. parts and trailing remaster,
// bonus-track and edition-label tags stripped. Live, acoustic, remix, edit, demo and version tags stay: they are different
// performances or mixes. The stripped feat. parts are returned for crediting (ADR-0008).
func Track(title string) TrackTitle {
	whole := clean(title)
	s, feats := stripFeats(whole)
	s = stripTrailing(s, isTrackTag)
	key, fellBack := finish(s, whole)
	if fellBack {
		feats = nil
	}
	return TrackTitle{Key: key, Feats: feats}
}

// isTrackTag accepts a group made only of remaster words (Remaster(ed), Digital(ly), Version, a year), only of
// "Bonus" and "Track", or a release edition label ("(Deluxe Version)", "- The Paradise Edition"); never the store
// type "EP"/"Single".
func isTrackTag(ws []string) bool {
	return allIn(ws, func(w string) bool { return isRemasterWord(w) || isYear(w) }, isRemaster) ||
		allIn(ws, isBonusWord, isBonus) || isEditionLabel(ws)
}
