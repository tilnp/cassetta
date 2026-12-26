package rewind_test

import (
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
)

// A guest may open the kinds that are on, as far back as each goes, and nothing that isn't available yet; the admin anything (ADR-0034).
func TestViewerMay(t *testing.T) {
	access := rewind.Access{
		Year:  rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 1}},
		Month: rewind.KindAccess{Enabled: false, Reach: rewind.Reach{All: true}},
		Week:  rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}},
	}
	guest := rewind.Viewer{Access: access, Today: day(t, "2026-12-25")}
	admin := rewind.Viewer{Admin: true, Today: day(t, "2026-12-25")}
	for address, may := range map[string]bool{
		"2026": true, "2025": true, "2024": false, "2027": false, "2026-12": false, "2020-01": false, "2026-W51": true, "2026-W52": false, "1999-W01": true, "2026-W53": false, "all": false,
	} {
		p := parse(t, address)
		if got := guest.May(p); got != may {
			t.Errorf("a guest may open %s: %v, want %v", address, got, may)
		}
		if !admin.May(p) {
			t.Errorf("the admin may not open %s", address)
		}
	}
	guest.Access.AllTime = true
	if !guest.May(parse(t, "all")) {
		t.Error("a guest may not open all time, though it is on")
	}
}

// A running week, month and year is upcoming, with the day it opens; a year not from its preview on, and all time never.
func TestUpcoming(t *testing.T) {
	for _, c := range []struct{ today, want string }{
		{"2026-06-15", "[all-time year 2026 2026-12-25 month 2026-06 2026-07-01 week 2026-W25 2026-06-22]"}, // a Monday
		{"2026-06-14", "[all-time year 2026 2026-12-25 month 2026-06 2026-07-01 week 2026-W24 2026-06-15]"},
		{"2026-12-24", "[all-time year 2026 2026-12-25 month 2026-12 2027-01-01 week 2026-W52 2026-12-28]"},
		{"2026-12-25", "[all-time year month 2026-12 2027-01-01 week 2026-W52 2026-12-28]"},
		{"2027-01-01", "[all-time year 2027 2027-12-25 month 2027-01 2027-02-01 week 2026-W53 2027-01-04]"},
	} {
		var got []string
		for _, o := range (rewind.Viewer{Admin: true, Today: day(t, c.today)}).Offers([]int64{day(t, c.today)}) {
			s := string(o.Kind)
			if u := o.Upcoming; u != nil {
				s += " " + u.String() + " " + timeframe.Date(u.AvailableFrom())
			}
			got = append(got, s)
		}
		if fmt.Sprint(got) != c.want {
			t.Errorf("on %s: %v, want %s", c.today, got, c.want)
		}
	}
}

func TestOpenings(t *testing.T) {
	today := day(t, "2026-12-25")
	for _, c := range []struct {
		name   string
		viewer rewind.Viewer
		want   string
	}{
		{"the admin", rewind.Viewer{Admin: true}, "[all-time year month week]"},
		{"nothing", rewind.Viewer{Access: rewind.Access{SingleDays: true, ListeningHabits: true}}, "[]"},
		{"the defaults", rewind.Viewer{Access: rewind.AccessFromKinds(timeframe.DefaultGuestKinds())}, "[year from 2021 month from 2025-11]"},
		{"all time and every week", rewind.Viewer{Access: rewind.Access{
			AllTime: true, Week: rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true, Previous: 3}},
		}}, "[all-time week]"},
		{"the newest week only", rewind.Viewer{Access: rewind.Access{Week: rewind.KindAccess{Enabled: true}}}, "[week from 2026-W51]"},
	} {
		c.viewer.Today = today
		open := c.viewer.Openings()
		got := make([]string, len(open))
		for i, o := range open {
			got[i] = string(o.Kind)
			if o.From != nil {
				got[i] += " from " + o.From.String()
			}
		}
		if fmt.Sprint(got) != c.want || open == nil {
			t.Errorf("%s: %v, want %s", c.name, got, c.want)
		}
	}
}
