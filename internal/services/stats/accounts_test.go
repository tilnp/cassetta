package stats_test

import (
	"testing"
)

// A dormant account's listens (ADR-0016: kept after a user change) count nowhere: not in the charts, the heatmap's
// days, even those between the current account's, nor the totals.
func TestDormantAccountCountsNowhere(t *testing.T) {
	f := newFixture(t)
	dormant, err := f.store.CreateAccount(t.Context(), "before", false, testNow)
	if err != nil {
		t.Fatal(err)
	}
	f.add(
		f.play("2025-03-01 10:00", "A", "T", "R"),
		f.play("2025-03-05 10:00", "A", "T", "R"),
	)
	current := f.acct
	f.acct = dormant.ID
	f.add(
		f.play("2025-02-27 10:00", "Old", "Old Song", "Old Album"),
		f.play("2025-03-01 12:00", "Old", "Old Song", "Old Album"),
		f.play("2025-03-03 10:00", "Old", "Old Song", "Old Album"),
		f.play("2025-03-07 10:00", "Old", "Old Song", "Old Album"),
	)
	f.acct = current

	ctx := admin(t)
	h, err := f.svc.Heatmap(ctx, allTime)
	if err != nil {
		t.Fatal(err)
	}
	wantHeat(t, h, "2025-03-01 1 180", "2025-03-05 1 180")
	tot, err := f.svc.Totals(ctx, allTime)
	if err != nil || tot.Plays != 2 || tot.Artists != 1 || tot.Releases != 1 || tot.Tracks != 1 {
		t.Fatalf("totals %+v, %v", tot, err)
	}
	for name, top := range map[string]func() (int64, error){
		"artists":  func() (int64, error) { c, err := f.svc.TopArtists(ctx, allTime); return c.Total, err },
		"tracks":   func() (int64, error) { c, err := f.svc.TopTracks(ctx, allTime); return c.Total, err },
		"releases": func() (int64, error) { c, err := f.svc.TopReleases(ctx, allTime); return c.Total, err },
	} {
		if total, err := top(); err != nil || total != 1 {
			t.Errorf("top %s: total %d, %v", name, total, err)
		}
	}
}
