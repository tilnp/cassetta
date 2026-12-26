// Package rewind holds the rules of Rewind that need no database (ADR-0033): its periods, what they are compared with, which
// ones a guest may open, and what is computed from the listens.
package rewind

import (
	"fmt"
	"strings"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// Period is a year, a month, an ISO week or all time, and its first and last local day (timeframe.DayOf, both included). All
// time has no days: First and Last are 0.
type Period struct {
	Kind        timeframe.Kind
	First, Last int64
}

// allTime is the address of all time.
const allTime = "all"

// Parse reads a period's address: 2025, 2025-03, 2025-W14 or all, a year in 0001 to 9999 whose days all are. Anything else is a
// *errs.ValidationError naming "period", rule "format", never the value.
func Parse(address string) (Period, error) {
	if address == allTime {
		return Period{Kind: timeframe.AllTime}, nil
	}
	kind := timeframe.Month
	switch {
	case strings.Contains(address, "W"):
		kind = timeframe.Week
	case !strings.Contains(address, "-"):
		kind = timeframe.Year
	}
	spec, err := timeframe.Parse(kind, address, "", "")
	if err != nil {
		return Period{}, &errs.ValidationError{Fields: []errs.FieldError{{Path: "period", Rule: "format"}}}
	}
	r := spec.Range(time.Time{}, time.UTC) // named days depend on neither the clock nor the zone
	return Period{Kind: kind, First: r.First, Last: r.Last}, nil
}

// Of is the period of kind, one of Rewind's, that a local day lies in.
func Of(kind timeframe.Kind, day int64) Period {
	t := timeframe.DayTime(day)
	switch kind {
	case timeframe.Year:
		return days(kind, time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(t.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC))
	case timeframe.Month:
		return days(kind, time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC))
	case timeframe.Week:
		monday := day - int64((t.Weekday()+6)%7)
		return Period{Kind: kind, First: monday, Last: monday + 6}
	default:
		return Period{Kind: timeframe.AllTime}
	}
}

// days is the period from one date to the day before another.
func days(kind timeframe.Kind, from, to time.Time) Period {
	return Period{Kind: kind, First: timeframe.DayOf(from.Unix()), Last: timeframe.DayOf(to.Unix()) - 1}
}

// String is the period's address, as Parse reads it.
func (p Period) String() string {
	t := timeframe.DayTime(p.First)
	switch p.Kind {
	case timeframe.Year:
		return fmt.Sprintf("%04d", t.Year())
	case timeframe.Month:
		return fmt.Sprintf("%04d-%02d", t.Year(), t.Month())
	case timeframe.Week:
		y, w := t.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	default:
		return allTime
	}
}

// Previous is the period of the same kind right before p; false for all time and for the first one an address can name.
func (p Period) Previous() (Period, bool) { return p.beside(p.First - 1) }

// Next is the period of the same kind right after p; false for all time and for the last one an address can name.
func (p Period) Next() (Period, bool) { return p.beside(p.Last + 1) }

func (p Period) beside(day int64) (Period, bool) {
	if p.Kind == timeframe.AllTime {
		return Period{}, false
	}
	q := Of(p.Kind, day)
	if q.First < firstDay || q.Last > lastDay {
		return Period{}, false
	}
	return q, true
}

// The first and last day an address can name: 0001-01-01 and 9999-12-31.
var (
	firstDay = timeframe.DayOf(time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix())
	lastDay  = timeframe.DayOf(time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC).Unix())
)

// Contains reports whether the local day is in the period.
func (p Period) Contains(day int64) bool {
	return p.Kind == timeframe.AllTime || (p.First <= day && day <= p.Last)
}
