package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Session is the longest run of listens less than half an hour apart: how long, how many, and its day.
type Session struct {
	Seconds, Plays int64
	Date           rewind.Date
}

// Binge is the artist heard most times in a row, at least ten, and the day that began.
type Binge struct {
	Artist Entry // with the plays of the run
	Date   rewind.Date
}

func (v view) session() *Session {
	s := v.facts.Session
	if s.Plays == 0 {
		return nil
	}
	return &Session{Seconds: s.Seconds, Plays: s.Plays, Date: v.dayOf(s.Start)}
}

func (v view) binge() *Binge {
	b := v.facts.Binge
	if b.Plays == 0 {
		return nil
	}
	return &Binge{Artist: v.artist(rewind.Ranked{ID: b.Artist, Plays: b.Plays}), Date: v.dayOf(b.Start)}
}

// dayOf is the day of what happened on a single one: only for who may see what single days held, else nothing, not even its month
// (ADR-0034).
func (v view) dayOf(at int64) rewind.Date {
	if !v.SeesDays() {
		return rewind.Date{}
	}
	return v.Date(timeframe.DayOf(at))
}
