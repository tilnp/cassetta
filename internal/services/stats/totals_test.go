package stats_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// The totals of a hand-computed fixture (ADR-0012): hidden entities' listens count in plays and time, excluded ones
// don't; an artist in several credits counts once; a guest's distinct counts leave out hidden entities and what is
// filed under a hidden artist, the admin's include them.
func TestTotalsHandComputed(t *testing.T) {
	f := newFixture(t)
	noDuration := f.play("2025-01-07 10:00", "", "Duet2", "")
	noDuration.DurationMS = 0 // unknown: counts 0
	f.add(
		on(with(f.play("2025-01-01 10:00", "", "Duet", ""), "Alpha", "Beta"), "Album X", "Alpha"),
		f.play("2025-01-02 10:00", "Alpha", "Solo", "Album X"),
		f.play("2025-01-03 10:00", "Beta", "B-Side", ""),
		f.play("2025-01-04 10:00", "Hush", "Secret", "Hush Album"),
		f.play("2025-01-05 10:00", "Gamma", "Guilty", "Gamma LP"),
		f.play("2025-01-06 10:00", "Gamma", "Noise", "Gamma LP"),
		with(noDuration, "Delta", "Hush"),
	)
	f.hide("artists", "Hush")
	f.hide("tracks", "Guilty")
	f.exclude("Noise")

	// Plays 1, 2, 3, 4, 5 and 7 (6 is excluded); 7's duration is unknown.
	// Admin: artists Alpha, Beta, Hush, Gamma, Delta; tracks Duet, Solo, B-Side, Secret, Guilty, Duet2; releases
	// Album X, Hush Album, Gamma LP (Noise is excluded, Guilty keeps Gamma LP).
	// Guest: Hush out (hidden); Secret out (filed under Hush) and Guilty (hidden); Hush Album out (filed under Hush).
	want := map[bool]stats.Totals{
		true:  {Plays: 6, DurationMS: 5 * 180_000, Distinct: persistence.Distinct{Artists: 5, Releases: 3, Tracks: 6}},
		false: {Plays: 6, DurationMS: 5 * 180_000, Distinct: persistence.Distinct{Artists: 4, Releases: 2, Tracks: 4}},
	}
	for isAdmin, w := range want {
		ctx := t.Context()
		if isAdmin {
			ctx = admin(t)
		}
		got, err := f.svc.Totals(ctx, allTime)
		if err != nil {
			t.Fatal(err)
		}
		got.Range = w.Range
		if got != w {
			t.Errorf("admin %v: totals %+v, want %+v", isAdmin, got, w)
		}
	}
}

// Totals count only the timeframe's listens; before setup they are zero.
func TestTotalsRangeAndBeforeSetup(t *testing.T) {
	f := newFixture(t)
	f.add(
		f.play("2024-12-31 23:59", "Alpha", "Old", "Old LP"),
		f.play("2025-01-01 00:00", "Beta", "New", ""),
	)
	got, err := f.svc.Totals(admin(t), q(timeframe.Year, "2025"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Plays != 1 || got.Distinct != (persistence.Distinct{Artists: 1, Tracks: 1}) {
		t.Fatalf("%+v", got)
	}
	empty := newFixtureIn(t, "UTC", false)
	if got, err := empty.svc.Totals(admin(t), allTime); err != nil || got.Plays != 0 || got.Distinct != (persistence.Distinct{}) {
		t.Fatalf("before setup: %+v, %v", got, err)
	}
}
