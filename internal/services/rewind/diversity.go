package rewind

// Diversity is how much of the period its top artists were: the share (0 to 1) of the plays with at least one of them, so that a
// play two of them share counts once, how many of them there are (ten, or all there were), and how many artists were
// played only once.
type Diversity struct {
	Share      float64
	Top        int
	PlayedOnce int64
}

func (v view) diversity() *Diversity {
	if len(v.artists) == 0 {
		return nil
	}
	return &Diversity{
		Share: float64(v.facts.TopPlays) / float64(v.facts.Plays), Top: len(v.artists), PlayedOnce: v.count(v.facts.PlayedOnce),
	}
}
