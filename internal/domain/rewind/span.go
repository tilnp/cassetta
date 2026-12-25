package rewind

import (
	"time"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Span is the days of the period up to and including today, first to last: the current one ends with today, a past one with its
// last day (ADR-0033). false for a period that hasn't begun. All time begins with the first day an address can name, before any
// listen.
func (p Period) Span(today int64) (first, last int64, ok bool) {
	if p.Kind == timeframe.AllTime {
		return firstDay, today, true
	}
	return p.First, min(p.Last, today), p.First <= today
}

// PreviousSpan is the days the period is compared with (ADR-0033): of a past one the whole period before it, of the current one
// the same days of that one, up to today's date in it. A year goes by the date, a month by the day's number, a week by the
// weekday; a day the previous one doesn't have is its last before that (31 March: all of February). false when there is
// nothing to compare with: for all time, a period that hasn't begun and the first one an address can name.
func (p Period) PreviousSpan(today int64) (first, last int64, ok bool) {
	q, ok := p.Previous()
	if !ok || today < p.First {
		return 0, 0, false
	}
	if today > p.Last {
		return q.First, q.Last, true
	}
	if p.Kind == timeframe.Week {
		return q.First, q.First + today - p.First, true
	}
	month, d := timeframe.DayTime(q.First).Month(), timeframe.DayTime(today).Day()
	if p.Kind == timeframe.Year {
		month = timeframe.DayTime(today).Month()
	}
	m := Of(timeframe.Month, timeframe.DayOf(time.Date(timeframe.DayTime(q.First).Year(), month, 1, 0, 0, 0, 0, time.UTC).Unix()))
	return q.First, min(m.First+int64(d)-1, m.Last), true
}
