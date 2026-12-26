package rewind

import "github.com/tilnp/cassetta/internal/domain/timeframe"

// Date is a day as exactly as a viewer may know it: the day, the week or the month it lies in, or nothing. The zero value is
// nothing.
type Date struct {
	kind timeframe.Kind // Day, Week, Month or ""
	day  int64          // the day, or the first of the period
}

// Date is the only way a date gets into an answer (ADR-0034): the finest the viewer may open. The admin gets the day, and so does
// a guest with "Single days"; else a guest gets the week if they may open its Rewind, else the month if they may open that,
// else nothing.
func (v Viewer) Date(day int64) Date {
	if v.SeesDays() {
		return Date{kind: timeframe.Day, day: day}
	}
	for _, kind := range []timeframe.Kind{timeframe.Week, timeframe.Month} {
		if p := Of(kind, day); v.May(p) {
			return Date{kind: kind, day: p.First}
		}
	}
	return Date{}
}

// DateOfWeek is Date for what is said of a whole week, by a day of it: the week, for who may know its days or open it, else the
// day's month, else nothing.
func (v Viewer) DateOfWeek(day int64) Date {
	if v.SeesDays() || v.May(Of(timeframe.Week, day)) {
		return Date{kind: timeframe.Week, day: Of(timeframe.Week, day).First}
	}
	return v.Date(day)
}

// SeesDays reports whether the viewer may see what single days held.
func (v Viewer) SeesDays() bool { return v.Admin || v.Access.SingleDays }

// SeesHabits reports whether the viewer may see the plays per hour and per weekday.
func (v Viewer) SeesHabits() bool { return v.Admin || v.Access.ListeningHabits }

// SeesKind reports whether the viewer may open periods of the kind at all, however far back: the bars of a chart by months or
// years follow it.
func (v Viewer) SeesKind(k timeframe.Kind) bool { return v.Admin || v.kind(k).Enabled }

// String is the date as it is written: 2025-03-14, or the address of its week or month, or "" for nothing.
func (d Date) String() string {
	switch d.kind {
	case "":
		return ""
	case timeframe.Day:
		return timeframe.Date(d.day)
	default:
		return Of(d.kind, d.day).String()
	}
}
