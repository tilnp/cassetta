package timeframe_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// fields is the 400's field list of err; nil when err is no *errs.ValidationError.
func fields(err error) []errs.FieldError {
	var ve *errs.ValidationError
	if !errors.As(err, &ve) {
		return nil
	}
	return ve.Fields
}

func fe(path, rule string) errs.FieldError { return errs.FieldError{Path: path, Rule: rule} }

// Parse accepts each kind with exactly the parameters it takes, in its format.
func TestParseAccepts(t *testing.T) {
	for _, c := range []struct{ kind, anchor, from, to string }{
		{"last-7-days", "", "", ""},
		{"last-30-days", "", "", ""},
		{"last-365-days", "", "", ""},
		{"all-time", "", "", ""},
		{"day", "2025-03-14", "", ""},
		{"day", "2024-02-29", "", ""}, // a leap day
		{"day", "0001-01-01", "", ""},
		{"day", "9999-12-31", "", ""},
		{"week", "2025-W09", "", ""},
		{"week", "2026-W53", "", ""}, // 2026 has 53 ISO weeks
		{"week", "2025-W01", "", ""},
		{"week", "0001-W01", "", ""},
		{"month", "2025-03", "", ""},
		{"month", "2025-12", "", ""},
		{"year", "2025", "", ""},
		{"year", "9999", "", ""},
		{"custom", "", "2025-01-01", "2025-03-31"},
		{"custom", "", "2025-01-01", "2025-01-01"}, // one day
	} {
		s, err := timeframe.Parse(timeframe.Kind(c.kind), c.anchor, c.from, c.to)
		if err != nil {
			t.Errorf("Parse(%q, %q, %q, %q): %v", c.kind, c.anchor, c.from, c.to, err)
			continue
		}
		if s.Kind != timeframe.Kind(c.kind) {
			t.Errorf("Parse(%q): kind %q", c.kind, s.Kind)
		}
	}
}

// Parse refuses with the parameter and the rule, never the value; every failing parameter is named.
func TestParseRefuses(t *testing.T) {
	for _, c := range []struct {
		kind, anchor, from, to string
		want                   []errs.FieldError
	}{
		{"", "", "", "", []errs.FieldError{fe("timeframe", "enum")}},
		{"decade", "", "", "", []errs.FieldError{fe("timeframe", "enum")}},
		{"All-Time", "", "", "", []errs.FieldError{fe("timeframe", "enum")}},
		// An anchor or a day for a kind without one.
		{"all-time", "2025", "", "", []errs.FieldError{fe("anchor", "anchorOnly")}},
		{"last-7-days", "", "2025-01-01", "", []errs.FieldError{fe("from", "customOnly")}},
		{"year", "2025", "", "2025-01-01", []errs.FieldError{fe("to", "customOnly")}},
		{"custom", "2025", "2025-01-01", "2025-01-02", []errs.FieldError{fe("anchor", "anchorOnly")}},
		// Missing.
		{"day", "", "", "", []errs.FieldError{fe("anchor", "required")}},
		{"week", "", "", "", []errs.FieldError{fe("anchor", "required")}},
		{"month", "", "", "", []errs.FieldError{fe("anchor", "required")}},
		{"year", "", "", "", []errs.FieldError{fe("anchor", "required")}},
		{"custom", "", "", "", []errs.FieldError{fe("from", "required"), fe("to", "required")}},
		{"custom", "", "2025-01-01", "", []errs.FieldError{fe("to", "required")}},
		// Malformed.
		{"day", "2025-02-29", "", "", []errs.FieldError{fe("anchor", "format")}}, // not a leap year
		{"day", "2025-13-01", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "2025-04-31", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "2025-3-14", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "0000-01-01", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "+025-03-14", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "2025-03-14 ", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"day", "２０２５-03-14", "", "", []errs.FieldError{fe("anchor", "format")}}, // fullwidth digits
		{"day", "2025", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"week", "2025-W53", "", "", []errs.FieldError{fe("anchor", "format")}}, // 2025 has 52 ISO weeks
		{"week", "2025-W00", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"week", "2025-W9", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"week", "2025-w09", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"week", "9999-W52", "", "", []errs.FieldError{fe("anchor", "format")}}, // ends in year 10000
		{"month", "2025-00", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"month", "2025-3", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"year", "0000", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"year", "10000", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"year", "-2025", "", "", []errs.FieldError{fe("anchor", "format")}},
		{"custom", "", "2025-01-32", "2025-02-01", []errs.FieldError{fe("from", "format")}},
		// A custom range's to before its from.
		{"custom", "", "2025-03-01", "2025-02-28", []errs.FieldError{fe("to", "notBeforeFrom")}},
	} {
		_, err := timeframe.Parse(timeframe.Kind(c.kind), c.anchor, c.from, c.to)
		if got := fields(err); !slices.Equal(got, c.want) {
			t.Errorf("Parse(%q, %q, %q, %q) = %v (%v), want %v", c.kind, c.anchor, c.from, c.to, got, err, c.want)
		}
	}
}
