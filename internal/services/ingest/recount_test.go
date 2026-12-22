package ingest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
)

// queue is what stale_entities holds.
func queue(t *testing.T, f fixture) []string {
	t.Helper()
	return sqlStrings(t, f.db, "SELECT what || ' ' || entity_id FROM stale_entities ORDER BY what, entity_id")
}

// misname gives every entity a wrong name and the releases a wrong flag, and queues each.
func misname(t *testing.T, f fixture) {
	t.Helper()
	sqlExec(t, f.db, "UPDATE artists SET name = 'wrong ' || id", "UPDATE tracks SET title = 'wrong ' || id",
		"UPDATE releases SET title = 'wrong ' || id, is_compilation = 1 - is_compilation",
		`INSERT INTO stale_entities (what, entity_id) SELECT 'artist_name', id FROM artists UNION ALL
		 SELECT 'track_title', id FROM tracks UNION ALL SELECT 'release_title', id FROM releases UNION ALL
		 SELECT 'is_compilation', id FROM releases`)
}

// A recount gives every queued value what the listens say and empties the queue; the generation, which the cached
// statistics are keyed by, moves with it, and only when something changed.
func TestRecountDrainsTheQueue(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", true), withRelease(rawListen(2, "b", "Air", "One"), "Moon", "Air"),
		withRelease(rawListen(3, "c", "Air", "Two"), "Moon", "Album Only"))
	want, flags := names(t, f), compilation(t, f)
	misname(t, f)
	// Entities that are gone by now.
	sqlExec(t, f.db, "INSERT INTO stale_entities (what, entity_id) VALUES ('artist_name', 999), ('track_title', 999), ('release_title', 999), ('is_compilation', 999)")

	generation := func() int64 {
		t.Helper()
		g, err := f.store.DBGeneration(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	before := generation()
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := names(t, f); !slices.Equal(got, want) {
		t.Fatalf("names %q, want %q", got, want)
	}
	if got := compilation(t, f); !slices.Equal(got, flags) {
		t.Fatalf("compilations %q, want %q", got, flags)
	}
	if got := queue(t, f); len(got) != 0 {
		t.Fatalf("left in the queue: %q", got)
	}
	after := generation()
	if after <= before {
		t.Fatalf("db_generation %d after %d: cached statistics keep the old names", after, before)
	}

	// Values that are right already: the queue is emptied, no statistic is invalidated.
	sqlExec(t, f.db, "INSERT INTO stale_entities (what, entity_id) VALUES ('artist_name', 1), ('is_compilation', 1)")
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := queue(t, f); len(got) != 0 || generation() != after {
		t.Fatalf("queue %q, db_generation %d; want empty, %d", got, generation(), after)
	}
}

// A locked name (an admin rename) stays.
func TestRecountKeepsALockedName(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "Air", "One"))
	sqlExec(t, f.db, "UPDATE artists SET name = 'Mine', name_locked = 1", "INSERT INTO stale_entities (what, entity_id) VALUES ('artist_name', 1)")
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, want := names(t, f), []string{"artist Mine", "track One"}; !slices.Equal(got, want) || len(queue(t, f)) != 0 {
		t.Fatalf("names %q, queue %q; want %q, none", got, queue(t, f), want)
	}
}

// cancelAfter cancels a context once the store has run some write transactions.
type cancelAfter struct {
	persistence.Writer
	writes int
	cancel func()
}

func (c *cancelAfter) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	err := c.Writer.Write(ctx, fn)
	if c.writes--; c.writes == 0 {
		c.cancel()
	}
	return err
}

// Canceled halfway, what was recounted is stored and the rest stays queued for the next one.
func TestRecountCanceledHalfway(t *testing.T) {
	f := newFixture(t)
	batch := make([]listen.Raw, 2*recountPage+recountPage/2)
	for i := range batch {
		batch[i] = rawListen(int64(i+1), "m", "A", fmt.Sprintf("Track %d", i))
	}
	f.ingest(t, 1, listen.OriginExport, batch...)
	sqlExec(t, f.db, "UPDATE tracks SET title = 'wrong'", "INSERT INTO stale_entities (what, entity_id) SELECT 'track_title', id FROM tracks")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	svc := NewService(&cancelAfter{Writer: f.store, writes: 1, cancel: cancel}, f.svc.log)
	if err := svc.Recount(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", err)
	}
	wrong := sqlInt(t, f.db, "SELECT count(*) FROM tracks WHERE title = 'wrong'")
	left := sqlInt(t, f.db, "SELECT count(*) FROM stale_entities")
	if wrong != left || left != int64(len(batch)-recountPage) {
		t.Fatalf("%d wrong names, %d queued; want %d of each", wrong, left, len(batch)-recountPage)
	}
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := sqlInt(t, f.db, "SELECT count(*) FROM tracks WHERE title = 'wrong'"); n != 0 || len(queue(t, f)) != 0 {
		t.Fatalf("%d wrong names, queue %q after the next recount", n, queue(t, f))
	}
}

// A value that can't be recounted (a broken stored list) stays queued, is reported, and holds up no other.
func TestRecountGoesPastABrokenEntity(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginAPI, vaListen(1, "a", true), withRelease(rawListen(2, "b", "Air", "One"), "Moon", "Air"))
	want := names(t, f)
	misname(t, f)
	const secret = "s3cr3t"
	sqlExec(t, f.db, `UPDATE listens SET mb_artists = '{"`+secret+`":1}' WHERE recording_msid = 'a'`)
	err := f.svc.Recount(t.Context())
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("err = %v, want one that names the entity only", err)
	}
	if got := names(t, f); !slices.Equal(got, want) {
		t.Fatalf("names %q, want %q", got, want)
	}
	if got, want := queue(t, f), []string{"is_compilation 1"}; !slices.Equal(got, want) {
		t.Fatalf("queue %q, want %q", got, want)
	}
}

// Other writers (a sign-in) get in between two transactions of a long recount: one ends once it has run for a while,
// not only when its page is done.
func TestRecountDoesNotHoldTheWriterForLong(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "A", "One"), rawListen(2, "b", "A", "Two"), rawListen(3, "c", "A", "Three"))
	sqlExec(t, f.db, "INSERT INTO stale_entities (what, entity_id) SELECT 'track_title', id FROM tracks")
	writes := &cancelAfter{Writer: f.store, cancel: func() {}}
	svc := NewService(writes, f.svc.log)
	now := testNow
	svc.now = func() time.Time { now = now.Add(recountHold); return now } // every entity takes that long
	if err := svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := -writes.writes; n < 3 || len(queue(t, f)) != 0 {
		t.Fatalf("%d transactions for 3 slow entities, queue %q; want one each, then none", n, queue(t, f))
	}
}

// panics is a store whose transactions meet a bug.
type panics struct{ persistence.Writer }

func (p panics) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	return p.Writer.Write(ctx, func(tx persistence.Tx) error {
		_ = fn(tx)
		panic("s3cr3t") // a panic value may quote a listen
	})
}

// A panic fails the recount and nothing else: no handler's recovery is above a job. The log names it without its value.
func TestRecountRecoversFromAPanic(t *testing.T) {
	f := newFixture(t)
	f.ingest(t, 1, listen.OriginExport, rawListen(1, "a", "A", "One"))
	sqlExec(t, f.db, "INSERT INTO stale_entities (what, entity_id) VALUES ('track_title', 1)")
	err := NewService(panics{f.store}, f.svc.log).Recount(t.Context())
	if err == nil || strings.Contains(err.Error(), "s3cr3t") || strings.Contains(f.log.String(), "s3cr3t") {
		t.Fatalf("err = %v, want one without the value; log %s", err, f.log)
	}
	if !strings.Contains(f.log.String(), `"panic":"string"`) || len(queue(t, f)) != 1 {
		t.Fatalf("queue %q, log %s; want the value queued and the panic logged", queue(t, f), f.log)
	}
}
