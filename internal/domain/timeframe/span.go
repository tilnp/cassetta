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
