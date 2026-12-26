package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// AvailableFrom is the first day on which the period can be opened (ADR-0033): of a week and a month the day after its last, of a year
// 25 December, as a preview until it is over. All time has no such day.
func (p Period) AvailableFrom() int64 {
	if p.Kind == timeframe.Year {
		return p.Last - 6
	}
	return p.Last + 1
}

// Available reports whether the period can be opened; all time always can. A period that is still running is treated like one that
// hasn't begun.
func (p Period) Available(today int64) bool {
	return p.Kind == timeframe.AllTime || today >= p.AvailableFrom()
}

// Preview reports whether the period is a year that can be opened though it isn't over.
func (p Period) Preview(today int64) bool {
	return p.Kind == timeframe.Year && p.Available(today) && today <= p.Last
}

// Newest is the latest available period of a kind.
func Newest(kind timeframe.Kind, today int64) Period {
	p := Of(kind, today)
	if q, ok := p.Previous(); ok && !p.Available(today) {
		return q
	}
	return p
}

// Span is the days of the period up to and including today, first to last: a year's preview and all time end with today, any other
// with its last day (ADR-0033). false for a period that isn't available. All time begins with the first day an address can
// name, before any listen.
func (p Period) Span(today int64) (first, last int64, ok bool) {
	if p.Kind == timeframe.AllTime {
		return firstDay, today, true
	}
	return p.First, min(p.Last, today), p.Available(today)
}

// PreviousSpan is the days the period is compared with (ADR-0033): the whole period before it, but of a year's preview the same dates
// of the year before, up to today's. false when there is nothing to compare with: for all time, a period that isn't available
// and the first one an address can name.
func (p Period) PreviousSpan(today int64) (first, last int64, ok bool) {
	q, ok := p.Previous()
	if !ok || !p.Available(today) {
		return 0, 0, false
	}
	if p.Preview(today) { // in late December the same date is as far from the year's end
		return q.First, q.Last - (p.Last - today), true
	}
	return q.First, q.Last, true
}
