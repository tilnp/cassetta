package timeframe

// WholeMonths reports whether s is a custom range of whole calendar months, the only custom range a guest may use
// (ADR-0014 amendment 2026-12-13): it starts on a month's first day and ends on a month's last day. No other kind is
// asked.
func (s Spec) WholeMonths() bool {
	return s.Kind == Custom && DayTime(s.first).Day() == 1 && DayTime(s.last+1).Day() == 1
}
