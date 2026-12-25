package art

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
)

var testNow = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

// fixture is a migrated store with the settings' defaults and a current account.
type fixture struct {
	t     *testing.T
	store *sqlite.Store
	db    *sqlite.DB
	svc   *Service
	log   *bytes.Buffer
	acct  int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	zone, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, zone); err != nil {
		t.Fatal(err)
	}
	a, err := store.CreateAccount(t.Context(), "tester", true, testNow)
	if err != nil {
		t.Fatal(err)
	}
	log := &bytes.Buffer{}
	return &fixture{
		t: t, store: store, db: db, log: log, acct: a.ID,
		svc: NewService(store, Options{
			Logger: slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})),
			Dir:    filepath.Join(t.TempDir(), "art"), Now: func() time.Time { return testNow },
		}),
	}
}

// heard is a listen at a second, which also makes its msid; caa is "" for a release without a cover.
func heard(at int64, artist, title, release, caa string) listen.Raw {
	return listen.Raw{
		ListenedAt: json.Number(strconv.FormatInt(at, 10)), RecordingMSID: fmt.Sprintf("00000000-0000-4000-8000-%012d", at),
		ArtistName: artist, TrackName: title, ReleaseName: release, Mapping: listen.Mapping{CAAReleaseMBID: caa},
	}
}

// ingest stores listens as a sync does: a stored one's mapping is updated.
func (f *fixture) ingest(ls ...listen.Raw) {
	f.t.Helper()
	svc := ingest.NewService(f.store, slog.New(slog.DiscardHandler))
	if _, err := svc.IngestBatch(f.t.Context(), f.acct, listen.OriginAPI, ls); err != nil {
		f.t.Fatal(err)
	}
	if err := svc.Recount(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) recompute() {
	f.t.Helper()
	if err := f.svc.Recompute(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) exec(stmts ...string) {
	f.t.Helper()
	for _, s := range stmts {
		if _, err := f.db.Write.ExecContext(f.t.Context(), s); err != nil {
			f.t.Fatalf("%s: %v", s, err)
		}
	}
}

func (f *fixture) strings(query string) []string {
	f.t.Helper()
	rows, err := f.db.Read.QueryContext(f.t.Context(), query)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// covers lists every cover by names, never by ids.
func (f *fixture) covers() []string {
	f.t.Helper()
	return f.strings(`
		SELECT 'album ' || r.title || ': ' || c.mbid FROM release_covers c JOIN releases r ON r.id = c.release_id
		UNION ALL
		SELECT 'track ' || x.title || ': ' || c.mbid FROM track_covers t JOIN tracks x ON x.id = t.track_id
		  JOIN release_covers c ON c.release_id = t.release_id
		UNION ALL
		SELECT 'artist ' || a.name || ': ' || c.mbid FROM artist_covers t JOIN artists a ON a.id = t.artist_id
		  JOIN release_covers c ON c.release_id = t.release_id
		ORDER BY 1`)
}

func (f *fixture) wantCovers(want ...string) {
	f.t.Helper()
	slices.Sort(want)
	if got := f.covers(); !slices.Equal(got, want) {
		f.t.Errorf("covers:\n got %q\nwant %q", got, want)
	}
}

func (f *fixture) generation() int64 {
	f.t.Helper()
	g, err := f.store.DBGeneration(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return g
}
