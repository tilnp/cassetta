package importexport

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// recounter stands in for the ingest service's recount.
type recounter struct {
	Ingester
	recount func(ctx context.Context) error
}

func (r recounter) Recount(ctx context.Context) error { return r.recount(ctx) }

// staleTrack stores track 1 with a wrong title, queued for a recount.
func staleTrack(t *testing.T, f fixture) {
	t.Helper()
	if _, err := f.svc.ingester.IngestBatch(t.Context(), f.account, listen.OriginExport, []listen.Raw{
		{ListenedAt: "1", RecordingMSID: "first", ArtistName: "Z", TrackName: "Right"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"UPDATE tracks SET title = 'wrong'", "INSERT INTO stale_entities (what, entity_id) VALUES ('track_title', 1)"} {
		if _, err := f.db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}

// finishes tells what the database held when the outcome was stored.
type finishes struct {
	Store
	atFinish func()
}

func (s finishes) FinishImportJob(ctx context.Context, id int64, status persistence.ImportStatus, class string,
	p persistence.ImportProgress, at time.Time,
) error {
	s.atFinish()
	return s.Store.FinishImportJob(ctx, id, status, class, p, at)
}

// An import recounts the queued names before its outcome is stored, so an import that shows as done shows them right;
// also one that fails after it stored batches.
func TestRunRecountsNamesBeforeTheOutcome(t *testing.T) {
	for name, fail := range map[string]bool{"ok": false, "failed after a batch": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			if fail {
				f.svc.ingester = &failSecond{Ingester: f.svc.ingester}
			}
			checked := false
			f.svc.store = finishes{f.svc.store, func() {
				checked = true
				if n := f.count(t, "SELECT count(*) FROM stale_entities"); n != 0 {
					t.Errorf("%d values still queued when the outcome was stored", n)
				}
				if n := f.count(t, "SELECT count(*) FROM tracks WHERE title = 'Right'"); n != 1 {
					t.Error("the title was still wrong when the outcome was stored")
				}
			}}
			j := f.openJob(t, sample(t))
			f.svc.run(t.Context(), j)
			want := persistence.ImportOK
			if fail {
				want = persistence.ImportFailed
			}
			if got := f.job(t, j.id); !checked || got.Status != want {
				t.Fatalf("job = %+v, want %s", got, want)
			}
		})
	}
}

// A recount has no deadline of its own (one name can have hundreds of thousands of spellings), but a shutdown cancels it
// at once; either way, and when it fails, the import ends as ok with its counts, and what is left stays queued.
func TestTheRecountDoesNotChangeTheOutcome(t *testing.T) {
	for name, c := range map[string]struct {
		shutdown bool
		level    string
	}{
		"fails":    {false, "WARN"},
		"shutdown": {true, "INFO"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			staleTrack(t, f)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.svc.ingester = recounter{f.svc.ingester, func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); ok {
					t.Error("the recount has a deadline")
				}
				if c.shutdown {
					cancel()
					<-ctx.Done()
				}
				return errors.New("interrupted (9)")
			}}
			j := f.openJob(t, sample(t))
			f.svc.run(ctx, j)
			if got := f.job(t, j.id); got.Status != persistence.ImportOK || got.Error != "" || got.Listens != 5 ||
				got.Inserted != 4 || got.FinishedAt.IsZero() {
				t.Fatalf("job = %+v, want ok with its counts", got)
			}
			if n := f.count(t, "SELECT count(*) FROM stale_entities"); n != 1 || !f.lockFree(t) {
				t.Fatalf("%d values queued, want 1; or the lock is held", n)
			}
			if want := `"level":"` + c.level + `","msg":"recounting names after the import failed"`; !strings.Contains(f.log.String(), want) {
				t.Fatalf("no %s: %s", want, f.log)
			}
		})
	}
}
