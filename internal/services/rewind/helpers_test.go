package rewind_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/rewind"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// everything is all a guest can be allowed.
var everything = domain.Access{
	Year:    domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}},
	Month:   domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}},
	Week:    domain.KindAccess{Enabled: true, Reach: domain.Reach{All: true}},
	AllTime: true, SingleDays: true, ListeningHabits: true,
}

// fixture is a store with an account and a service whose clock can be set: 2025-12-31 14:00 in Ljubljana at first, a Wednesday: 2025 is a preview.
type fixture struct {
	t     *testing.T
	store *sqlite.Store
	db    *sqlite.DB
	stats *stats.Service
	svc   *rewind.Service
	loc   *time.Location
	now   time.Time
	acct  int64
	n     int // listens built, for unique msids
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixtureWithoutAccount(t)
	a, err := f.store.CreateAccount(t.Context(), "tester", true, f.now)
	if err != nil {
		t.Fatal(err)
	}
	f.acct = a.ID
	return f
}

func newFixtureWithoutAccount(t *testing.T) *fixture {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, db: db, store: sqlite.NewStore(db, sqlite.EmbeddedMigrations()), loc: loc, now: time.Date(2025, 12, 31, 13, 0, 0, 0, time.UTC)}
	if err := settings.Seed(t.Context(), f.store, loc); err != nil {
		t.Fatal(err)
	}
	f.serve(f.store)
	return f
}

// serve makes the fixture's service read from store.
func (f *fixture) serve(store rewind.Store) {
	p := period.NewService(f.store, period.Options{Now: func() time.Time { return f.now }})
	f.stats = stats.NewService(f.store, p, stats.Options{Now: func() time.Time { return f.now }})
	f.svc = rewind.NewService(store, p, f.stats.Results())
}

// guests sets what guests may see of Rewind.
func (f *fixture) guests(a domain.Access) {
	f.t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.store.SetSetting(f.t.Context(), persistence.SettingGuestRewind, raw); err != nil {
		f.t.Fatal(err)
	}
}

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
	f.n++
	return listen.Raw{
		ListenedAt:    json.Number(strconv.FormatInt(f.at(local).Unix(), 10)),
		RecordingMSID: fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n),
		ArtistName:    artist, TrackName: title, ReleaseName: release, DurationMS: 180_000,
	}
}

// with credits the listen to several artists through the submitter's list (ADR-0008).
func with(l listen.Raw, artists ...string) listen.Raw {
	l.ArtistName, l.ArtistNames = strings.Join(artists, " & "), artists
	return l
}

func (f *fixture) add(ls ...listen.Raw) {
	f.t.Helper()
	res, err := ingest.NewService(f.store, slog.New(slog.DiscardHandler)).IngestBatch(f.t.Context(), f.acct, listen.OriginExport, ls)
	if err != nil {
		f.t.Fatal(err)
	}
	if res.Inserted != len(ls) {
		f.t.Fatalf("inserted %d of %d: %+v", res.Inserted, len(ls), res)
	}
}

// change runs statements that change the statistics (nothing in the app edits the catalog).
func (f *fixture) change(stmts ...string) {
	f.t.Helper()
	for _, s := range stmts {
		if _, err := f.db.Write.ExecContext(f.t.Context(), s); err != nil {
			f.t.Fatalf("%s: %v", s, err)
		}
	}
	if err := f.store.Write(f.t.Context(), func(tx persistence.Tx) error { tx.StatsChanged(); return nil }); err != nil {
		f.t.Fatal(err)
	}
}

// hide hides an entity by its display name.
func (f *fixture) hide(table, name string) {
	f.t.Helper()
	col := "title"
	if table == "artists" {
		col = "name"
	}
	f.change(fmt.Sprintf("UPDATE %s SET visibility = 1 WHERE %s = '%s'", table, col, name))
}

// excludeGone excludes the listens of the tracks called "Gone" by hand (bit 1).
func (f *fixture) excludeGone() {
	f.t.Helper()
	f.change("UPDATE listens SET excluded = 1 WHERE track_name = 'Gone'")
}

func admin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// open is a period's cards for the admin, or for a guest.
func (f *fixture) open(ctx context.Context, address string) rewind.Rewind {
	f.t.Helper()
	p, err := domain.Parse(address)
	if err != nil {
		f.t.Fatal(err)
	}
	r, err := f.svc.Period(ctx, p)
	if err != nil {
		f.t.Fatalf("%s: %v", address, err)
	}
	return r
}

// times are n listens like l, a minute apart.
func (f *fixture) times(n int, l listen.Raw) []listen.Raw {
	f.t.Helper()
	at, err := l.ListenedAt.Int64()
	if err != nil {
		f.t.Fatal(err)
	}
	out := make([]listen.Raw, n)
	for i := range out {
		f.n++
		out[i] = l
		out[i].ListenedAt = json.Number(strconv.FormatInt(at+int64(i)*60, 10))
		out[i].RecordingMSID = fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n)
	}
	return out
}
