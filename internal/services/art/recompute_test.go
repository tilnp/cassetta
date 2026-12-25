package art

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

func TestRecompute(t *testing.T) {
	f := newFixture(t)
	f.ingest(
		heard(100, "Alpha", "Song", "First", mbid1),
		heard(200, "Alpha", "Song", "First", mbid1),
		heard(300, "Alpha", "Song", "First", mbid2), // a minority
		heard(400, "Alpha", "Song", "Second", mbid3),
		heard(500, "Alpha", "Other", "Second", mbid3),
		heard(600, "Alpha", "Bare", "Third", ""),
		heard(700, "Alpha", "Loose", "", ""),
		heard(800, "Beta", "Tune", "Fourth", "not-an-mbid"),
	)
	f.recompute()
	f.wantCovers(
		"album First: "+mbid1, "album Second: "+mbid3,
		"track Song: "+mbid1, "track Other: "+mbid3,
		"artist Alpha: "+mbid1,
	)

	// Another listen tips the artist to the other album.
	f.ingest(heard(900, "Alpha", "Other", "Second", mbid3), heard(901, "Alpha", "Other", "Second", mbid3))
	f.recompute()
	f.wantCovers(
		"album First: "+mbid1, "album Second: "+mbid3,
		"track Song: "+mbid1, "track Other: "+mbid3,
		"artist Alpha: "+mbid3,
	)

	// ListenBrainz maps listens to another release: the album's cover follows, and what points at the album with it.
	f.ingest(heard(100, "Alpha", "Song", "First", mbid2), heard(200, "Alpha", "Song", "First", mbid2))
	f.recompute()
	f.wantCovers(
		"album First: "+mbid2, "album Second: "+mbid3,
		"track Song: "+mbid2, "track Other: "+mbid3,
		"artist Alpha: "+mbid3,
	)

	// The mapping goes: no cover.
	f.ingest(heard(100, "Alpha", "Song", "First", ""), heard(200, "Alpha", "Song", "First", ""), heard(300, "Alpha", "Song", "First", ""))
	f.recompute()
	f.wantCovers("album Second: "+mbid3, "track Song: "+mbid3, "track Other: "+mbid3, "artist Alpha: "+mbid3)
}

// ADR-0012, ADR-0022: a hidden album keeps its own cover (the admin sees it), but stands in for nothing, and neither does
// an album filed under a hidden artist. An excluded album has no counted listens, so it has none at all.
func TestRecomputeLeavesHiddenAlbumsOut(t *testing.T) {
	f := newFixture(t)
	f.ingest(
		heard(100, "Alpha", "Song", "First", mbid1), heard(200, "Alpha", "Song", "First", mbid1),
		heard(300, "Alpha", "Song", "Second", mbid2),
	)
	f.recompute()
	hide := func(stmts ...string) {
		t.Helper()
		f.exec(stmts...)
		if err := f.store.Write(t.Context(), func(tx persistence.Tx) error { tx.StatsChanged(); return nil }); err != nil {
			t.Fatal(err)
		}
		f.recompute()
	}
	hide(`UPDATE releases SET visibility = 1 WHERE title = 'First'`)
	f.wantCovers("album First: "+mbid1, "album Second: "+mbid2, "track Song: "+mbid2, "artist Alpha: "+mbid2)
	hide(`UPDATE artists SET visibility = 1`)
	f.wantCovers("album First: "+mbid1, "album Second: "+mbid2)
	hide(`UPDATE artists SET visibility = 0`, `UPDATE releases SET visibility = 2 WHERE title = 'First'`,
		`UPDATE listens SET excluded = 2 WHERE release_name = 'First'`)
	f.wantCovers("album Second: "+mbid2, "track Song: "+mbid2, "artist Alpha: "+mbid2)
}

// A run that finds nothing to change leaves db_generation, so the statistics stay cached; one at an unchanged generation
// doesn't even read the listens.
func TestRecomputeAgainWritesNothing(t *testing.T) {
	f := newFixture(t)
	f.ingest(heard(100, "Alpha", "Song", "First", mbid1))
	f.recompute()
	gen, marker := f.generation(), f.strings(`SELECT value FROM settings WHERE key = 'covers_generation'`)
	if want := []string{fmt.Sprint(gen)}; !slices.Equal(marker, want) {
		t.Fatalf("covers_generation = %q, want %q", marker, want)
	}
	reads := &countingStore{Store: f.store}
	f.svc.store = reads
	f.recompute()
	if reads.each != 0 {
		t.Fatalf("%d reads at the same generation", reads.each)
	}
	f.exec(`DELETE FROM settings WHERE key = 'covers_generation'`)
	f.recompute()
	if reads.each != 3 || reads.changes != 0 || f.generation() != gen {
		t.Fatalf("%d reads, %d changes, generation %d; want 3, 0, %d", reads.each, reads.changes, f.generation(), gen)
	}
}

func TestRecomputeWithoutAnAccount(t *testing.T) {
	f := newFixture(t)
	f.exec(`DELETE FROM accounts`)
	f.recompute()
	if got := f.strings(`SELECT value FROM settings WHERE key = 'covers_generation'`); len(got) != 0 {
		t.Fatalf("covers_generation = %q before setup", got)
	}
}

// countingStore counts the reads and the changes, fails when told to, and calls onReplace before a write.
type countingStore struct {
	*sqlite.Store
	each, batches, changes int
	fail                   error
	onReplace              func()
}

func (s *countingStore) EachCover(ctx context.Context, kind persistence.Kind, account int64, fn func(persistence.CoverRow) error) error {
	s.each++
	return s.Store.EachCover(ctx, kind, account, fn)
}

func (s *countingStore) ReplaceCovers(ctx context.Context, kind persistence.Kind, changes []persistence.CoverChange) error {
	if len(changes) > 0 {
		s.batches++
	}
	s.changes += len(changes)
	if s.onReplace != nil {
		s.onReplace()
	}
	if s.fail != nil {
		return s.fail
	}
	return s.Store.ReplaceCovers(ctx, kind, changes)
}

// The writer is held for a bounded number of changes at a time.
func TestRecomputeWritesInBatches(t *testing.T) {
	f := newFixture(t)
	var ls []listen.Raw
	for i := range int64(25) {
		ls = append(ls, heard(100+i, fmt.Sprintf("Artist %d", i), "Song", fmt.Sprintf("Album %d", i), mbid1))
	}
	f.ingest(ls...)
	counting := &countingStore{Store: f.store}
	f.svc.store, f.svc.batch = counting, 10
	f.recompute()
	if counting.batches != 9 || counting.changes != 75 { // 25 albums, tracks and artists, each in 10, 10, 5
		t.Fatalf("%d changes in %d batches, want 75 in 9", counting.changes, counting.batches)
	}
	if n := len(f.covers()); n != 75 {
		t.Fatalf("%d covers, want 75", n)
	}
}

// After a failure, a shutdown or a change by somebody else the marker stays behind, so the next run does it all again.
func TestRecomputeThatDoesNotFinishRunsAgain(t *testing.T) {
	boom := errors.New("boom")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for name, tc := range map[string]struct {
		ctx    context.Context //nolint:containedctx // a test case
		store  func(f *fixture) *countingStore
		want   error
		covers int
	}{
		"a failed write": {t.Context(), func(f *fixture) *countingStore {
			return &countingStore{Store: f.store, fail: boom}
		}, boom, 0},
		"a shutdown": {ctx, func(f *fixture) *countingStore {
			return &countingStore{Store: f.store, onReplace: cancel}
		}, context.Canceled, 0},
		"a write by another process": {t.Context(), func(f *fixture) *countingStore {
			return &countingStore{Store: f.store, onReplace: func() {
				f.exec(`UPDATE settings SET value = value + 1 WHERE key = 'db_generation'`)
			}}
		}, nil, 3},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.ingest(heard(100, "Alpha", "Song", "First", mbid1))
			f.svc.store = tc.store(f)
			if err := f.svc.Recompute(tc.ctx); !errors.Is(err, tc.want) {
				t.Fatalf("Recompute = %v, want %v", err, tc.want)
			}
			if got := f.strings(`SELECT value FROM settings WHERE key = 'covers_generation'`); len(got) != 0 {
				t.Fatalf("covers_generation = %q", got)
			}
			if n := len(f.covers()); n != tc.covers {
				t.Fatalf("%d covers, want %d", n, tc.covers)
			}
			f.svc.store = f.store
			f.recompute()
			f.wantCovers("album First: "+mbid1, "track Song: "+mbid1, "artist Alpha: "+mbid1)
		})
	}
}

// A bug on some input must not take the job down with it: no handler's recovery is above a job.
func TestRecomputeSurvivesAPanic(t *testing.T) {
	f := newFixture(t)
	f.ingest(heard(100, "Secret Artist", "Song", "First", mbid1))
	f.svc.store = &countingStore{Store: f.store, onReplace: func() { panic("Secret Artist") }}
	if err := f.svc.Recompute(t.Context()); !errors.Is(err, errPanicked) {
		t.Fatalf("err = %v, want errPanicked", err)
	}
	if log := f.log.String(); !strings.Contains(log, "panicked") || strings.Contains(log, "Secret Artist") {
		t.Fatalf("log: %s", log)
	}
}

// ADR-0028: after any sequence of syncs, re-mapped listens included, the covers are those of a computation from scratch.
func TestRecomputeEqualsFromScratch(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // a test's own numbers
	ids := []string{mbid1, mbid2, mbid3, "", "nonsense"}
	for range 12 {
		f := newFixture(t)
		for range 6 {
			batch := make([]listen.Raw, 1+rng.IntN(12))
			for i := range batch {
				batch[i] = heard(100+rng.Int64N(30), fmt.Sprint("Artist ", rng.IntN(3)), fmt.Sprint("Song ", rng.IntN(3)),
					[]string{"", "One", "Two", "Three"}[rng.IntN(4)], ids[rng.IntN(len(ids))])
			}
			f.ingest(batch...)
			f.recompute()
		}
		incremental := f.covers()
		f.exec(`DELETE FROM release_covers`, `DELETE FROM settings WHERE key = 'covers_generation'`)
		f.recompute()
		if scratch := f.covers(); !slices.Equal(incremental, scratch) {
			t.Fatalf("incremental:\n%q\nfrom scratch:\n%q", incremental, scratch)
		}
	}
}
