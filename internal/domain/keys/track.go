package keys

import "strings"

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
// bonus-track and edition-label tags stripped, and the remaining trailing groups in the round-bracket form. Live, acoustic, remix, edit, demo and version tags stay: they are different
// performances or mixes. The stripped feat. parts are returned for crediting (ADR-0008).
func Track(title string) TrackTitle {
	whole := clean(title)
	s, feats := stripFeats(whole)
	s = stripTrailing(s, isTrackTag)
	key, fellBack := finish(bracketForm(s), whole)
	if fellBack {
		key, feats = Fold(bracketForm(whole)), nil
	}
	return TrackTitle{Key: key, Feats: feats}
}

// bracketForm writes every trailing group in the round-bracket form, so "Title - X", "Title (X)" and "Title [X]"
// are one key: "Title (X)". Groups are taken from the end (bracketed or dashed, as trailingGroup finds them) and
// trimmed; brackets inside a group stay. A dashed tail with unbalanced brackets ends the walk.
func bracketForm(s string) string {
	var groups []string
	for {
		rest, content, ok := trailingGroup(s)
		if !ok || !balanced(content) {
			break
		}
		groups = append(groups, strings.TrimSpace(content))
		s = rest
	}
	if len(groups) == 0 {
		return s
	}
	var b strings.Builder
	b.WriteString(s)
	for i := len(groups) - 1; i >= 0; i-- {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString("(" + groups[i] + ")")
	}
	return b.String()
}

// balanced reports whether s's round and square brackets (nesting together) close in order.
func balanced(s string) bool {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

// isTrackTag accepts a group made only of remaster words (Remaster(ed), Digital(ly), Version, a year), only of
// "Bonus" and "Track", or a release edition label ("(Deluxe Version)", "- The Paradise Edition"); never the store
// type "EP"/"Single".
func isTrackTag(ws []string) bool {
	return allIn(ws, func(w string) bool { return isRemasterWord(w) || isYear(w) }, isRemaster) ||
		allIn(ws, isBonusWord, isBonus) || isEditionLabel(ws)
}
