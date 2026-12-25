package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// Clock is the plays per hour of the day, in the configured zone, and the hour with the most (the earliest of equals).
type Clock struct {
	Hours [24]int64
	Peak  int
}

// Weekdays are the plays per weekday, Monday first, and the day with the most (the earliest of equals).
type Weekdays struct {
	Days [7]int64
	Peak int
}

// clock and weekdays are listening habits, which a guest sees only when the admin allows it (ADR-0034).
func (v view) clock() *Clock {
	if v.facts.Plays == 0 || !v.SeesHabits() {
		return nil
	}
	return &Clock{Hours: v.facts.Hours, Peak: peak(v.facts.Hours[:])}
}

// weekdays is nil in a week too, where each is one day of the breakdown.
func (v view) weekdays() *Weekdays {
	if v.facts.Plays == 0 || v.span.kind == timeframe.Week || !v.SeesHabits() {
		return nil
	}
	var w Weekdays
	for _, d := range v.facts.Days {
		w.Days[(timeframe.DayTime(d.Day).Weekday()+6)%7] += d.Plays
	}
	w.Peak = peak(w.Days[:])
	return &w
}

func peak(plays []int64) (at int) {
	for i, n := range plays {
		if n > plays[at] {
			at = i
		}
	}
	return at
}
