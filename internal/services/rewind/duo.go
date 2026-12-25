package rewind

import "github.com/tilnp/cassetta/internal/domain/rewind"

// Duo are the two artists credited together most, at least ten times, and how often. A pair with a hidden artist is none, for
// the admin either.
type Duo struct {
	A, B  Entry
	Plays int64
}

func (v view) duo() *Duo {
	d := v.facts.Duo
	if d.Plays == 0 {
		return nil
	}
	return &Duo{A: v.artist(rewind.Ranked{ID: d.A}), B: v.artist(rewind.Ranked{ID: d.B}), Plays: d.Plays}
}
