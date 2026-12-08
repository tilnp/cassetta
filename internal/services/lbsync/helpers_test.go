package lbsync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// testNow is the fixture's clock: listens are placed relative to it.
var testNow = time.Unix(1_765_000_000, 0)

// syncBuffer is a log sink safe for the job's goroutine.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// bulkStore records AfterBulkWrite's kinds.
type bulkStore struct {
	*sqlite.Store
	mu    sync.Mutex
	kinds []persistence.BulkKind
}

func (b *bulkStore) AfterBulkWrite(ctx context.Context, kind persistence.BulkKind) error {
	b.mu.Lock()
	b.kinds = append(b.kinds, kind)
	b.mu.Unlock()
	return b.Store.AfterBulkWrite(ctx, kind)
}

func (b *bulkStore) Kinds() []persistence.BulkKind {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.kinds)
}

// fixture is the sync service over a real database with the current account "rob", the real ingest path and the
// fake LB, which no request waits for (the pacing sleeps nothing).
type fixture struct {
	svc     *Service
	store   *bulkStore
	db      *sqlite.DB
	ingest  *ingest.Service
	fake    *lbfake.Server
	lock    *joblock.Lock
	log     *syncBuffer
	account persistence.Account
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := &bulkStore{Store: sqlite.NewStore(db, sqlite.EmbeddedMigrations())}
	tz, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, tz); err != nil {
		t.Fatal(err)
	}
	rules, err := json.Marshal(domaintime.Fingerprint(tz)) // as serve's start stores them; `cassetta check` reads them
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingTimezoneRules, rules); err != nil {
		t.Fatal(err)
	}
	acct, err := store.CreateAccount(t.Context(), "rob", true, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	log := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fake := lbfake.New()
	fake.AddUser("rob")
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	lb, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, Logger: logger,
		Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
	})
	if err != nil {
		t.Fatal(err)
	}
	ing := ingest.NewService(store, logger)
	lock := joblock.New(dir)
	opts := Options{Now: func() time.Time { return testNow }, Logger: logger}
	return fixture{
		svc: NewService(store, ing, lb, lock, opts), store: store, db: db, ingest: ing, fake: fake, lock: lock,
		log: log, account: acct,
	}
}

// incremental runs an incremental sync for rob synchronously and returns its run.
func (f fixture) incremental(t *testing.T) Run {
	t.Helper()
	j, err := f.svc.newJob(t.Context(), f.account, persistence.SyncIncremental)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.run(t.Context(), j)
	r, err := f.store.SyncRun(t.Context(), j.id)
	if err != nil {
		t.Fatal(err)
	}
	return runOf(r)
}

// raw is a listen with an artist and a track, ts seconds before testNow.
func raw(ago time.Duration, msid, artist, track string) listen.Raw {
	return listen.Raw{
		ListenedAt: json.Number(fmt.Sprint(testNow.Add(-ago).Unix())), RecordingMSID: msid,
		ArtistName: artist, TrackName: track,
	}
}

// importListens stores listens as an export import does.
func (f fixture) importListens(t *testing.T, listens ...listen.Raw) {
	t.Helper()
	if _, err := f.ingest.IngestBatch(t.Context(), f.account.ID, listen.OriginExport, listens); err != nil {
		t.Fatal(err)
	}
}

// onLB puts listens on the fake LB.
func (f fixture) onLB(listens ...listen.Raw) {
	for _, l := range listens {
		f.fake.Add("rob", lbfake.ListenJSON(l))
	}
}

func sqlStrings(t *testing.T, db *sqlite.DB, query string) []string {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
