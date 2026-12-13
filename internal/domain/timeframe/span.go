package timeframe

import "time"

// ShorterThanAMonth reports whether s is a custom range that spans less than a month, the least a guest may use
// (ADR-0014 amendment 2026-12-13). A range spans a month when its last day is at least the day before the same day
// of the next month, or the day before that month's last day when it has no such day: from 14 March at least to 13
// April, from 31 January at least to 27 February (28 in a leap year). No other kind is ever short: the presets and
// anchors are the admin's to allow or not.
func (s Spec) ShorterThanAMonth() bool {
	if s.Kind != Custom {
		return false
	}
	y, m, d := DayTime(s.first).Date()
	next := time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC) // time.Date carries December into January
	ny, nm, _ := next.Date()
	if days := int(civilDay(ny, nm+1, 1) - civilDay(ny, nm, 1)); d > days {
		d = days
	}
	return s.last < civilDay(ny, nm, d)-1
}

// UpTo is s with a custom range's last day capped at day, so a guest's span counts only the days that can have
// plays: a range that runs past today (security review) or lies wholly after it is short. Any other kind is
// returned as it is.
func (s Spec) UpTo(day int64) Spec {
	if s.Kind == Custom {
		s.last = min(s.last, day)
	}
	return s
}

// WholeMonths reports whether s is a custom range of whole calendar months, the only kind a guest may use (ADR-0014
// amendment 2026-12-13): it starts on a month's first day and ends on a month's last day. No other kind is asked.
func (s Spec) WholeMonths() bool {
	return s.Kind == Custom && DayTime(s.first).Day() == 1 && DayTime(s.last+1).Day() == 1
}
