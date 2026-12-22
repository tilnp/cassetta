package sqlite_test

import (
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// The queue holds each value once, hands them out in order, a page at a time, and forgets a dropped one.
func TestStaleQueue(t *testing.T) {
	db := openTemp(t)
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	a2, a10 := persistence.Stale{What: persistence.StaleArtistName, ID: 2}, persistence.Stale{What: persistence.StaleArtistName, ID: 10}
	c1 := persistence.Stale{What: persistence.StaleCompilation, ID: 1}
	r1 := persistence.Stale{What: persistence.StaleRelease, ID: 1}
	t1 := persistence.Stale{What: persistence.StaleTrackTitle, ID: 1}
	next := func(after persistence.Stale, limit int) []persistence.Stale {
		t.Helper()
		var got []persistence.Stale
		inTx(t, s, func(tx persistence.Tx) {
			var err error
			if got, err = tx.NextStale(t.Context(), after, limit); err != nil {
				t.Fatal(err)
			}
		})
		return got
	}
	if got := next(persistence.Stale{}, 10); len(got) != 0 {
		t.Fatalf("a new database's queue holds %v", got)
	}
	inTx(t, s, func(tx persistence.Tx) {
		for _, values := range [][]persistence.Stale{{t1, a10, r1}, nil, {a2, c1, a10}} {
			if err := tx.QueueStale(t.Context(), values); err != nil {
				t.Fatal(err)
			}
		}
	})
	if got, want := next(persistence.Stale{}, 10), []persistence.Stale{a2, a10, c1, r1, t1}; !slices.Equal(got, want) {
		t.Fatalf("queue %v, want %v", got, want)
	}
	if got, want := next(a2, 2), []persistence.Stale{a10, c1}; !slices.Equal(got, want) {
		t.Fatalf("two after %v: %v, want %v", a2, got, want)
	}
	inTx(t, s, func(tx persistence.Tx) {
		for _, v := range []persistence.Stale{a10, a10, t1} { // dropping one that isn't queued is no error
			if err := tx.DropStale(t.Context(), v); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.QueueStale(t.Context(), []persistence.Stale{{What: "label", ID: 1}}); err == nil {
			t.Error("an unknown value was queued")
		}
	})
	if got, want := next(persistence.Stale{}, 10), []persistence.Stale{a2, c1, r1}; !slices.Equal(got, want) {
		t.Fatalf("after dropping: %v, want %v", got, want)
	}
}
