//go:build bench

package bench

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/check"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/timezone"
	"github.com/tilnp/cassetta/internal/synth"
)

// minRate is the ingest floor (ADR-0013 amendment, item 6): below it, stop and ask the owner.
const minRate = 10_000

const batchSize = 1_000

// variants is the share of listens that spell their names in another case: their names must be recounted.
const variants = 0.3

// maxRecompute bounds computing every cover (ADR-0022): above it, stop and ask the owner.
const maxRecompute = 10 * time.Second

// TestBenchIngest ingests the M0 shape's 1M listens in batches of 1,000 through IngestBatch, 30 % of them in a second
// spelling, recounts the names at the end and computes the covers, as a job does: the rate includes both. Then it times
// the operations that run on a database that size.
func TestBenchIngest(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(ctx, db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, _ := domaintime.LoadZone("Europe/Ljubljana")
	if err := settings.Seed(ctx, store, tz); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateAccount(ctx, "bench", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	svc := ingest.NewService(store, slog.New(slog.DiscardHandler))
	covers := art.NewService(store, art.Options{Logger: slog.New(slog.DiscardHandler)})

	cfg := synth.M0(1)
	cfg.Variants, cfg.Covers = variants, synth.RealCovers
	var (
		batch    []listen.Raw
		inserted int
		last     []listen.Raw // the final batch, re-mapped below
	)
	start := time.Now()
	for l := range cfg.Listen {
		if batch = append(batch, l); len(batch) == batchSize {
			inserted += ingestBatch(ctx, t, svc, batch)
			last, batch = batch, nil
		}
	}
	if len(batch) > 0 {
		inserted += ingestBatch(ctx, t, svc, batch)
	}
	batches := time.Since(start)
	if err := svc.Recount(ctx); err != nil {
		t.Fatal(err)
	}
	recounted := time.Since(start)
	if err := covers.Recompute(ctx); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("of it, the recount of the names at the end: %s", (recounted - batches).Round(time.Millisecond))
	t.Logf("of it, computing every cover: %s (at most %s)", (elapsed - recounted).Round(time.Millisecond), maxRecompute)
	if elapsed-recounted > maxRecompute {
		t.Errorf("computing every cover took %s, over %s (ADR-0022): stop and ask the owner", elapsed-recounted, maxRecompute)
	}
	rate := float64(inserted) / elapsed.Seconds()
	t.Logf("ingest: %d listens in %s: %.0f listens/s (floor %d)", inserted, elapsed.Round(time.Millisecond), rate, minRate)
	if rate < minRate {
		t.Errorf("ingest throughput %.0f listens/s is below the floor of %d (ADR-0013): stop and ask the owner", rate, minRate)
	}

	timed(t, "ANALYZE after the import", func() error { return store.AfterBulkWrite(ctx, persistence.BulkImport) })

	for i := range last {
		last[i].Mapping = listen.Mapping{
			RecordingMBID: last[i].Mapping.RecordingMBID,
			MBArtists:     []credits.MBArtist{{CreditName: last[i].ArtistName, JoinPhrase: " "}},
		}
	}
	timed(t, "a sync batch re-mapping 1,000 listens (re-resolve, cleanup, refresh, recount)", func() error {
		res, err := svc.IngestBatch(ctx, 1, listen.OriginAPI, last)
		if err != nil {
			return err
		}
		if res.Updated != len(last) {
			t.Errorf("re-mapped %d of %d", res.Updated, len(last))
		}
		return svc.Recount(ctx)
	})
	timed(t, "computing the covers again after that batch", func() error { return covers.Recompute(ctx) })

	for _, q := range []string{
		`INSERT INTO credits (id, raw_name, primary_artist_id, display_name) VALUES (1000000, 'x', 1, 'x')`,
		`INSERT INTO credit_artists (credit_id, position, artist_id, credited_name) VALUES (1000000, 0, 1, 'x')`,
		`INSERT INTO tracks (id, artist_id, title, created_at) VALUES (1000000, 1, 'x', 0)`,
		`INSERT INTO track_keys (scope_artist_id, key, track_id) VALUES (1, 'bench orphan', 1000000)`,
	} {
		if _, err := db.Write.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	timed(t, "deleting one orphaned credit and one orphaned track (foreign key checks scan listens)", func() error {
		return store.Write(ctx, func(tx persistence.Tx) error {
			n, err := tx.CleanUp(ctx, persistence.Touched{Credits: []int64{1000000}, Tracks: []int64{1000000}})
			if err == nil && (n.Credits != 1 || n.Tracks != 1) {
				t.Errorf("cleaned %+v", n)
			}
			return err
		})
	})

	tzSvc := timezone.NewService(store, joblock.New(dir), slog.New(slog.DiscardHandler))
	timed(t, "timezone rebuild (incl. ANALYZE)", func() error { return tzSvc.Set(ctx, "America/New_York") })

	timed(t, "cassetta check", func() error {
		v, err := check.Run(ctx, store)
		if err == nil && len(v) > 0 {
			t.Errorf("violations at 1M listens: %+v", v)
		}
		return err
	})

	if fi, err := os.Stat(filepath.Join(dir, "cassetta.db")); err == nil {
		t.Logf("database file: %d MB", fi.Size()>>20)
	}
}

func ingestBatch(ctx context.Context, t *testing.T, svc *ingest.Service, batch []listen.Raw) int {
	t.Helper()
	res, err := svc.IngestBatch(ctx, 1, listen.OriginExport, batch)
	if err != nil {
		t.Fatal(err)
	}
	return res.Inserted
}

func timed(t *testing.T, what string, fn func() error) {
	t.Helper()
	start := time.Now()
	if err := fn(); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	t.Logf("%s: %s", what, time.Since(start).Round(time.Millisecond))
}
