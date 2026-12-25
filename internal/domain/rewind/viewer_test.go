package rewind_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/rewind"
)

// A guest may open the kinds that are on, as far back as each goes, and nothing in the future; the admin anything (ADR-0034).
func TestViewerMay(t *testing.T) {
	access := rewind.Access{
		Year:  rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 1}},
		Month: rewind.KindAccess{Enabled: false, Reach: rewind.Reach{All: true}},
		Week:  rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}},
	}
	guest := rewind.Viewer{Access: access, Today: day(t, "2026-12-25")}
	admin := rewind.Viewer{Admin: true, Today: day(t, "2026-12-25")}
	for address, may := range map[string]bool{
		"2026": true, "2025": true, "2024": false, "2027": false, "2026-12": false, "2020-01": false, "2026-W52": true, "1999-W01": true, "2026-W53": false, "all": false,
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
