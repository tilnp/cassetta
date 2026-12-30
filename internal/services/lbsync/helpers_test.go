package lbsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/check"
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

// bulkStore records AfterBulkWrite's kinds. StageListens drops a listen whose msid is dropMSID: a staging bug the
// swap's count check catches (set it before a sync, which the fixture runs synchronously).
type bulkStore struct {
	*sqlite.Store
	mu       sync.Mutex
	kinds    []persistence.BulkKind
	dropMSID string
}

func (b *bulkStore) StageListens(ctx context.Context, runID int64, listens []persistence.StagedListen) error {
	kept := slices.DeleteFunc(slices.Clone(listens), func(l persistence.StagedListen) bool {
		return b.dropMSID != "" && l.RecordingMSID == b.dropMSID
	})
	return b.Store.StageListens(ctx, runID, kept)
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
	flaky   *flaky
	lock    *joblock.Lock
	log     *syncBuffer
	account persistence.Account
	warmer  *warmer
}

// warmer counts the warm-ups; fail makes them fail; at, set before the sync starts, runs at
// each.
type warmer struct {
	calls atomic.Int64
	fail  atomic.Bool
	at    func()
}

func (w *warmer) Warm(context.Context) error {
	w.calls.Add(1)
	if w.at != nil {
		w.at()
	}
	if w.fail.Load() {
		return errors.New("boom")
	}
	return nil
}

// flaky passes requests to the fake LB, except: from request failFrom on (1-based; 0: never) it answers 400 (the
// walk fails as upstream, after the retries); failCount fails the listen-count requests alike;
// htmlCount answers them all with an HTML page; html is how many HTML pages it sends before each good answer; hangUp
// closes every connection unanswered; from request blockFrom on it answers nothing until the client goes away,
// signalling blocked once.
type flaky struct {
	next      http.Handler
	n         atomic.Int64
	failFrom  atomic.Int64
	failCount atomic.Bool
	htmlCount atomic.Bool
	html      atomic.Int64
	hangUp    atomic.Bool
	blockFrom atomic.Int64
	blocked   chan struct{}
}

func (h *flaky) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := h.n.Add(1)
	if from := h.blockFrom.Load(); from > 0 && n >= from {
		select {
		case h.blocked <- struct{}{}:
		default:
		}
		<-r.Context().Done()
		return
	}
	if h.hangUp.Load() {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	}
	from := h.failFrom.Load()
	if from > 0 && n >= from || h.failCount.Load() && strings.HasSuffix(r.URL.Path, "/listen-count") {
		http.Error(w, `{"code": 400, "error": "no"}`, http.StatusBadRequest)
		return
	}
	if every := h.html.Load() + 1; every > 1 && n%every != 0 || h.htmlCount.Load() && strings.HasSuffix(r.URL.Path, "/listen-count") {
		page := lbfake.HTMLPage(secret)
		w.Header()["Content-Type"] = page.Header["Content-Type"]
		_, _ = w.Write([]byte(page.Body))
		return
	}
	h.next.ServeHTTP(w, r)
}

// pageSize is the fixture's LB page: small, so that a sync pages.
const pageSize = 2

func newFixture(t *testing.T) fixture {
	t.Helper()
	return newFixturePaged(t, pageSize)
}

// newFixturePaged is newFixture with LB pages of size listens.
func newFixturePaged(t *testing.T, size int) fixture {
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
	fl := &flaky{next: fake, blocked: make(chan struct{}, 1)}
	srv := httptest.NewServer(fl)
	t.Cleanup(srv.Close)
	lb, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, Logger: logger, PageSize: size,
		Sleep: func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
	})
	if err != nil {
		t.Fatal(err)
	}
	ing := ingest.NewService(store, logger)
	lock := joblock.New(dir)
	w := &warmer{}
	opts := Options{Now: func() time.Time { return testNow }, Logger: logger, Warmer: w}
	return fixture{
		svc: NewService(store, ing, lb, lock, opts), store: store, db: db, ingest: ing, fake: fake, flaky: fl,
		lock: lock, log: log, account: acct, warmer: w,
	}
}

// incremental runs an incremental sync for rob synchronously and returns its run.
func (f fixture) incremental(t *testing.T) Run {
	t.Helper()
	return f.sync(t, Request{Mode: persistence.SyncIncremental})
}

// sync runs a sync for rob synchronously and returns its run.
func (f fixture) sync(t *testing.T, req Request) Run {
	t.Helper()
	j, err := f.svc.newJob(t.Context(), f.account, req)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.runTracked(t.Context(), j, func() error { return nil }) // the lock isn't taken: the test holds the job
	r, err := f.store.SyncRun(t.Context(), j.id)
	if err != nil {
		t.Fatal(err)
	}
	return runOf(r)
}

// dump is every row of every table but sync_runs (the run records itself), each table's rows sorted.
func dump(t *testing.T, db *sqlite.DB) []string {
	t.Helper()
	tables := sqlStrings(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		AND name != 'sync_runs' ORDER BY name`)
	var out []string
	for _, table := range tables {
		rows, err := db.Read.QueryContext(t.Context(), "SELECT * FROM "+table) //nolint:gosec // a name from sqlite_schema
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		var lines []string
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, fmt.Sprintf("%s %q", table, vals))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
		slices.Sort(lines)
		out = append(out, lines...)
	}
	return out
}

// noViolations runs `cassetta check`'s invariants.
func noViolations(t *testing.T, f fixture) {
	t.Helper()
	if v, err := check.Run(t.Context(), f.store); err != nil || len(v) > 0 {
		t.Fatalf("violations %+v, %v", v, err)
	}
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

func ptr[T any](v T) *T { return &v }

// lockFree reports whether the job lock can be taken (and releases it again).
func (f *fixture) lockFree(t *testing.T) bool {
	t.Helper()
	release, err := f.lock.TryAcquire()
	if err != nil {
		return false
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	return true
}
