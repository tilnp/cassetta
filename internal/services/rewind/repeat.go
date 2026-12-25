package rewind

import (
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// OnRepeat is the track with the most plays within one ISO week, with those plays, and the week as exactly as the viewer may know.
type OnRepeat struct {
	Track Entry
	Week  rewind.Date
}

// onRepeat is nil in a week, whose top track says the same.
func (v view) onRepeat() *OnRepeat {
	r := v.facts.Repeat
	if r.Track == 0 || v.span.kind == timeframe.Week {
		return nil
	}
	// The week's days within the period: a week that begins before it isn't dated to the month before.
	return &OnRepeat{Track: *v.track(r.Track, r.Plays), Week: v.DateOfWeek(max(r.Week, v.span.first))}
}
