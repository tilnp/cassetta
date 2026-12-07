package timezone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// store wraps the real store: during runs inside the rebuild's transaction after the rebuild (a failure there rolls
// it back), and AfterBulkWrite is recorded.
type store struct {
	*sqlite.Store
	during  func() error
	bulk    []persistence.BulkKind
	bulkErr error
}

func (s *store) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	return s.Store.Write(ctx, func(tx persistence.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		if s.during != nil {
			return s.during()
		}
		return nil
	})
}

func (s *store) AfterBulkWrite(_ context.Context, kind persistence.BulkKind) error {
	s.bulk = append(s.bulk, kind)
	return s.bulkErr
}

type fixture struct {
	svc   *Service
	store *store
	db    *sqlite.DB
	lock  *joblock.Lock
	log   *bytes.Buffer
}

// times straddle both 2024 DST changes in Ljubljana and New York, and New Year.
var times = []int64{
	1711846800, // 2024-03-31 01:00 UTC: Ljubljana has just moved to CEST
	1711843200, // 00:00 UTC, still CET
	1710054000, // 2024-03-10 07:00 UTC: New York has just moved to EDT
	1730000000, // 2024-10-27 03:33 UTC, after Ljubljana's change back
	1735689599, // 2024-12-31 23:59:59 UTC
	1735689600, // 2025-01-01 00:00 UTC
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
	s := &store{Store: sqlite.NewStore(db, sqlite.EmbeddedMigrations())}
	if err := settings.Seed(t.Context(), s, zone(t, "Europe/Ljubljana")); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "bob"} {
		if _, err := s.CreateAccount(t.Context(), u, u == "alice", time.Unix(0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	in := ingest.NewService(s.Store, slog.New(slog.DiscardHandler))
	for i, ts := range times {
		raw := listen.Raw{ListenedAt: json.Number(fmt.Sprint(ts)), RecordingMSID: "m", ArtistName: "A", TrackName: "T"}
		if _, err := in.IngestBatch(t.Context(), int64(i%2+1), listen.OriginAPI, []listen.Raw{raw}); err != nil {
			t.Fatal(err)
		}
	}
	lock := joblock.New(dir)
	var log bytes.Buffer
	return fixture{
		svc: NewService(s, lock, slog.New(slog.NewJSONHandler(&log, nil))), store: s, db: db, lock: lock, log: &log,
	}
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := domaintime.LoadZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// state is everything a rebuild may change: each listen's local_ts, the zone, its rules and db_generation.
func (f fixture) state(t *testing.T) []string {
	t.Helper()
	rows, err := f.db.Read.QueryContext(t.Context(), `SELECT listened_at || ' ' || local_ts FROM listens
		UNION ALL SELECT key || ' ' || value FROM settings WHERE key IN ('timezone', 'timezone_rules', 'db_generation') ORDER BY 1`)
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

func (f fixture) wantLocalTS(t *testing.T, name string) {
	t.Helper()
	loc := zone(t, name)
	for _, row := range f.state(t) {
		var ts, local int64
		if _, err := fmt.Sscanf(row, "%d %d", &ts, &local); err != nil {
			continue // a setting
		}
		if want := domaintime.LocalTS(ts, loc); local != want {
			t.Errorf("listen at %d: local_ts %d, want %d (%s)", ts, local, want, name)
		}
	}
}

func TestSetRebuildsLocalTS(t *testing.T) {
	f := newFixture(t)
	f.wantLocalTS(t, "Europe/Ljubljana")
	gen, _ := f.store.DBGeneration(t.Context())
	if err := f.svc.Set(t.Context(), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	f.wantLocalTS(t, "America/New_York")
	if v, err := f.store.Setting(t.Context(), persistence.SettingTimezone); err != nil || string(v) != `"America/New_York"` {
		t.Fatalf("timezone setting %s, %v", v, err)
	}
	if g, _ := f.store.DBGeneration(t.Context()); g != gen+1 {
		t.Fatalf("db_generation %d, want %d", g, gen+1)
	}
	if !slices.Equal(f.store.bulk, []persistence.BulkKind{persistence.BulkTimezone}) {
		t.Fatalf("AfterBulkWrite calls %q", f.store.bulk)
	}
	if got := f.log.String(); !strings.Contains(got, `"listens":6`) || strings.Contains(got, "New_York") {
		t.Fatalf("log %s: want the count, not the zone", got)
	}
}

// rules is the stored timezone_rules setting.
func (f fixture) rules(t *testing.T) domaintime.ZoneRules {
	t.Helper()
	v, err := f.store.Setting(t.Context(), persistence.SettingTimezoneRules)
	if err != nil {
		t.Fatal(err)
	}
	var r domaintime.ZoneRules
	if err := json.Unmarshal(v, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// TestSetStoresTheRules: the zone's fingerprint is stored with it (ADR-0014); a failed change keeps both.
func TestSetStoresTheRules(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.Set(t.Context(), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	if got, want := f.rules(t), domaintime.Fingerprint(zone(t, "America/New_York")); got != want {
		t.Fatalf("timezone_rules = %+v, want %+v", got, want)
	}
	before := f.state(t)
	f.store.during = func() error { return errors.New("disk full") }
	if err := f.svc.Set(t.Context(), "Asia/Kathmandu"); err == nil {
		t.Fatal("Set reported success after its transaction failed")
	}
	if !slices.Equal(before, f.state(t)) {
		t.Fatalf("a failed change left %q, want %q", f.state(t), before)
	}
}

// TestSetSameZone: the same zone changes no listen, but still bumps the generation (rolling periods depend on
// it) and is harmless.
func TestSetSameZone(t *testing.T) {
	f := newFixture(t)
	gen, _ := f.store.DBGeneration(t.Context())
	if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err != nil {
		t.Fatal(err)
	}
	f.wantLocalTS(t, "Europe/Ljubljana")
	if g, _ := f.store.DBGeneration(t.Context()); g != gen+1 {
		t.Fatalf("db_generation %d, want %d", g, gen+1)
	}
}

func TestSetBusy(t *testing.T) {
	f := newFixture(t)
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	before := f.state(t)
	if err := f.svc.Set(t.Context(), "America/New_York"); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("Set with the lock held: %v, want ErrBusy", err)
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("a refused rebuild changed something")
	}
}

// TestSetHoldsTheLock: while the rebuild runs, no other job can start; afterwards the lock is free.
func TestSetHoldsTheLock(t *testing.T) {
	f := newFixture(t)
	var during error
	f.store.during = func() error {
		release, err := f.lock.TryAcquire()
		if err == nil {
			_ = release()
		}
		during = err
		return nil
	}
	if err := f.svc.Set(t.Context(), "America/New_York"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(during, errs.ErrBusy) {
		t.Fatalf("a job lock attempt during the rebuild: %v, want ErrBusy", during)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatalf("the lock after the rebuild: %v", err)
	}
	_ = release()
}

func TestSetFailureKeepsOldState(t *testing.T) {
	f := newFixture(t)
	before := f.state(t)
	f.store.during = func() error { return errors.New("disk full") }
	if err := f.svc.Set(t.Context(), "America/New_York"); err == nil {
		t.Fatal("Set reported success after its transaction failed")
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("a failed rebuild changed something")
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatalf("the lock after a failed rebuild: %v", err)
	}
	_ = release()
}

func TestSetRefusesAnInvalidZone(t *testing.T) {
	f := newFixture(t)
	before := f.state(t)
	for _, z := range []string{
		"", "Local", "Mars/Olympus_Mons", "../../etc/passwd", "/etc/localtime", strings.Repeat("A/", 40),
		"localtime", "posixrules", "right/Europe/Berlin", "Europe/./Ljubljana", "Europe//Ljubljana", // host zoneinfo only
	} {
		err := f.svc.Set(t.Context(), z)
		var v *errs.ValidationError
		if !errors.As(err, &v) || len(v.Fields) != 1 || v.Fields[0].Path != "/timezone" {
			t.Errorf("%q: %v, want a validation error on /timezone", z, err)
		}
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("an invalid zone changed something")
	}
}

// TestSetStatisticsFailure: the rebuild is committed, so a failed ANALYZE is logged, not returned.
func TestSetStatisticsFailure(t *testing.T) {
	f := newFixture(t)
	f.store.bulkErr = errors.New("interrupted")
	if err := f.svc.Set(t.Context(), "America/New_York"); err != nil {
		t.Fatalf("Set = %v, want nil: the new zone is committed", err)
	}
	f.wantLocalTS(t, "America/New_York")
	if !strings.Contains(f.log.String(), `"level":"WARN"`) {
		t.Fatalf("log %s: want a warning", f.log.String())
	}
}
