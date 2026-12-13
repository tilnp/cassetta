package stats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// testNow is the fixtures' clock: 2025-06-15 14:00 in Ljubljana.
var testNow = time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)

// fixture is a migrated store with settings seeded for a zone and, unless noAccount, a current account.
type fixture struct {
	t     *testing.T
	store *sqlite.Store
	db    *sqlite.DB
	path  string // the database file, for a second connection
	svc   *stats.Service
	loc   *time.Location
	now   time.Time
	acct  int64
	n     int // listens built, for unique msids
}

func newFixture(t *testing.T) *fixture { return newFixtureIn(t, "Europe/Ljubljana", true) }

func newFixtureIn(t *testing.T, zone string, withAccount bool) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cassetta.db")
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	loc, err := domaintime.LoadZone(zone)
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, loc); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, store: store, db: db, path: path, loc: loc, now: testNow}
	if withAccount {
		a, err := store.CreateAccount(t.Context(), "tester", true, testNow)
		if err != nil {
			t.Fatal(err)
		}
		f.acct = a.ID
	}
	f.svc = stats.NewService(store, period.NewService(store, period.Options{}), stats.Options{Now: func() time.Time { return f.now }})
	return f
}

func admin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// at is a local wall-clock time in the fixture's zone, "2025-03-14 10:00".
func (f *fixture) at(local string) time.Time {
	f.t.Helper()
	ts, err := time.ParseInLocation("2006-01-02 15:04", local, f.loc)
	if err != nil {
		f.t.Fatal(err)
	}
	return ts
}

// play is a listen of artist's title on release ("" for none) at a local time, 3 minutes long.
func (f *fixture) play(local, artist, title, release string) listen.Raw {
	f.t.Helper()
	return f.playAt(f.at(local), artist, title, release)
}

// playAt is play at an instant.
func (f *fixture) playAt(at time.Time, artist, title, release string) listen.Raw {
	f.n++
	return listen.Raw{
		ListenedAt:    json.Number(strconv.FormatInt(at.Unix(), 10)),
		RecordingMSID: fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n),
		ArtistName:    artist, TrackName: title, ReleaseName: release, DurationMS: 180_000,
	}
}

// with credits the listen to several artists through the submitter's list (ADR-0008).
func with(l listen.Raw, artists ...string) listen.Raw {
	l.ArtistName, l.ArtistNames = strings.Join(artists, " & "), artists
	return l
}

// add ingests listens as an export.
func (f *fixture) add(ls ...listen.Raw) {
	f.t.Helper()
	res, err := ingest.NewService(f.store, slog.New(slog.DiscardHandler)).IngestBatch(f.t.Context(), f.acct,
		listen.OriginExport, ls)
	if err != nil {
		f.t.Fatal(err)
	}
	if res.Inserted != len(ls) {
		f.t.Fatalf("inserted %d of %d: %+v", res.Inserted, len(ls), res)
	}
}

// exec runs statements on the writer, e.g. to hide an entity (editing arrives in M11).
func (f *fixture) exec(stmts ...string) {
	f.t.Helper()
	for _, s := range stmts {
		if _, err := f.db.Write.ExecContext(f.t.Context(), s); err != nil {
			f.t.Fatalf("%s: %v", s, err)
		}
	}
}

// hide sets an entity's visibility to hidden by its display name.
func (f *fixture) hide(table, name string) {
	f.t.Helper()
	col := "title"
	if table == "artists" {
		col = "name"
	}
	f.exec(fmt.Sprintf("UPDATE %s SET visibility = 1 WHERE %s = '%s'", table, col, name))
}

// exclude marks listens excluded by hand (bit 1) by their track title.
func (f *fixture) exclude(title string) {
	f.t.Helper()
	f.exec(fmt.Sprintf("UPDATE listens SET excluded = 1 WHERE track_name = '%s'", title))
}

func q(kind timeframe.Kind, anchor string) stats.Query {
	return stats.Query{Timeframe: kind, Anchor: anchor}
}

var allTime = stats.Query{Timeframe: timeframe.AllTime}

// entries renders a chart as "rank name plays" lines, with the artist for tracks and releases.
func entries(c stats.Chart) []string {
	out := []string{}
	for _, e := range c.Entries {
		s := fmt.Sprintf("%d %s %d", e.Rank, e.Name, e.Plays)
		if e.ArtistName != "" {
			s = fmt.Sprintf("%d %s/%s %d", e.Rank, e.ArtistName, e.Name, e.Plays)
		}
		out = append(out, s)
	}
	return out
}

func wantEntries(t *testing.T, c stats.Chart, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := entries(c); !slices.Equal(got, want) {
		t.Fatalf("chart = %q, want %q", got, want)
	}
}

// wantFields checks a 400's fields.
func wantFields(t *testing.T, err error, want ...errs.FieldError) {
	t.Helper()
	var ve *errs.ValidationError
	if !errors.As(err, &ve) || !slices.Equal(ve.Fields, want) {
		t.Fatalf("err = %v, want a 400 with %v", err, want)
	}
}
