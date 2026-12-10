package timeframe

import (
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Spec is a parsed timeframe: a kind and, for an anchor or a custom range, its days. Range resolves it.
type Spec struct {
	Kind Kind
	// first and last are the local days (DayOf numbers) of an anchor or a custom range, both included; unused for
	// the rolling presets and all time, which Range resolves from the clock.
	first, last int64
}

// DayOf numbers of the dates a timeframe may name: 0001-01-01 to 9999-12-31.
var (
	minDay = civilDay(1, time.January, 1)
	maxDay = civilDay(9999, time.December, 31)
)

// Parse checks a timeframe's parameters (ADR-0014): the kind, an anchor for day (2025-03-14), week (ISO,
// 2025-W09), month (2025-03) and year (2025), and from and to (days, both included) for custom. A refusal is a
// *errs.ValidationError naming each failing parameter and its rule, never the value: timeframe "enum"; anchor,
// from or to "required" (missing), "format" (malformed, or no such day or week in 0001–9999), "anchorOnly" (an
// anchor for a kind without one), "customOnly" (from or to for a kind that isn't custom); to "notBeforeFrom".
func Parse(kind Kind, anchor, from, to string) (Spec, error) {
	if !kind.Valid() {
		return Spec{}, invalid(errs.FieldError{Path: "timeframe", Rule: "enum"})
	}
	var bad []errs.FieldError
	fail := func(path, rule string) { bad = append(bad, errs.FieldError{Path: path, Rule: rule}) }
	s := Spec{Kind: kind}
	anchored := kind == Day || kind == Week || kind == Month || kind == Year
	switch {
	case anchored && anchor == "":
		fail("anchor", "required")
	case anchored:
		first, last, ok := parseAnchor(kind, anchor)
		if !ok {
			fail("anchor", "format")
		}
		s.first, s.last = first, last
	case anchor != "":
		fail("anchor", "anchorOnly")
	}
	if kind == Custom {
		f, fok := parseDay("from", from, fail)
		l, lok := parseDay("to", to, fail)
		if fok && lok && l < f {
			fail("to", "notBeforeFrom")
		}
		s.first, s.last = f, l
	} else {
		if from != "" {
			fail("from", "customOnly")
		}
		if to != "" {
			fail("to", "customOnly")
		}
	}
	if bad != nil {
		return Spec{}, invalid(bad...)
	}
	return s, nil
}

func invalid(f ...errs.FieldError) error { return &errs.ValidationError{Fields: f} }

// parseDay parses a custom range's day parameter, reporting a missing or malformed one through fail.
func parseDay(name, v string, fail func(path, rule string)) (int64, bool) {
	if v == "" {
		fail(name, "required")
		return 0, false
	}
	d, ok := parseDate(v)
	if !ok {
		fail(name, "format")
	}
	return d, ok
}

// parseAnchor is the first and last day of an anchor of kind.
func parseAnchor(kind Kind, a string) (first, last int64, ok bool) {
	switch kind {
	case Day:
		d, ok := parseDate(a)
		return d, d, ok
	case Week:
		// YYYY-Www: the ISO week's Monday to Sunday. Week 1 holds the year's first Thursday, so its Monday is
		// the Monday on or before January 4.
		if len(a) != 8 || a[4] != '-' || a[5] != 'W' {
			return 0, 0, false
		}
		y, yok := digits(a[:4])
		w, wok := digits(a[6:])
		if !yok || !wok || y < 1 || w < 1 || w > 53 {
			return 0, 0, false
		}
		jan4 := civilDay(y, time.January, 4)
		monday := jan4 - weekdayFromMonday(jan4) + 7*int64(w-1)
		if gy, gw := DayTime(monday).ISOWeek(); gy != y || gw != w { // no week 53 that year
			return 0, 0, false
		}
		return monday, monday + 6, monday >= minDay && monday+6 <= maxDay
	case Month:
		if len(a) != 7 || a[4] != '-' {
			return 0, 0, false
		}
		y, yok := digits(a[:4])
		m, mok := digits(a[5:])
		if !yok || !mok || y < 1 || m < 1 || m > 12 {
			return 0, 0, false
		}
		first := civilDay(y, time.Month(m), 1)
		return first, civilDay(y, time.Month(m)+1, 1) - 1, true
	case Year:
		y, yok := digits(a)
		if len(a) != 4 || !yok || y < 1 {
			return 0, 0, false
		}
		return civilDay(y, time.January, 1), civilDay(y+1, time.January, 1) - 1, true
	}
	return 0, 0, false
}

// parseDate parses YYYY-MM-DD, a day that exists in 0001–9999.
func parseDate(s string) (int64, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return 0, false
	}
	y, yok := digits(s[:4])
	m, mok := digits(s[5:7])
	d, dok := digits(s[8:])
	if !yok || !mok || !dok || y < 1 || m < 1 || m > 12 || d < 1 {
		return 0, false
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d { // time.Date normalizes 02-30 to 03-02
		return 0, false
	}
	return civilDay(y, time.Month(m), d), true
}

// digits parses a non-empty run of ASCII digits; at most 4, so it never overflows.
func digits(s string) (int, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	n := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// civilDay is the DayOf number of a calendar date (normalized as time.Date does).
func civilDay(y int, m time.Month, d int) int64 {
	return DayOf(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix())
}

// weekdayFromMonday is 0 for a Monday through 6 for a Sunday.
func weekdayFromMonday(day int64) int64 {
	return int64((DayTime(day).Weekday() + 6) % 7)
}

// SecondsPerDay is the length of a local day in local_ts (ADR-0014): always 86,400, whatever DST does.
const SecondsPerDay = 86_400

// DayOf is the local day of a local_ts: days since 1970-01-01, floored, so a negative local_ts (a listen in
// 1970-01-01's first hours west of UTC) is day −1, not 0. SQLite's / truncates toward zero; queries floor alike.
func DayOf(localTS int64) int64 {
	d := localTS / SecondsPerDay
	if localTS%SecondsPerDay < 0 {
		d--
	}
	return d
}

// DayTime is the start of a local day as a UTC time (its date is the local date).
func DayTime(day int64) time.Time { return time.Unix(day*SecondsPerDay, 0).UTC() }

// Date is a local day as YYYY-MM-DD.
func Date(day int64) string { return DayTime(day).Format(time.DateOnly) }
