package rewind

// DeepDive is an album and how many different tracks of it were played: at least five, never "all", since nobody knows how
// many it has.
type DeepDive struct {
	Release Entry
	Tracks  int64
}

func (v view) deepDives() (out []DeepDive) {
	for _, r := range v.facts.DeepDives {
		out = append(out, DeepDive{Release: v.release(r.Release, 0), Tracks: r.Tracks})
	}
	return out
}
