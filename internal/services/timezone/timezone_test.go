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
	"sync"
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

// TestSetSameZone: the zone that is already set, with this binary's rules, changes nothing at all: no local_ts, no db_generation, no ANALYZE
// (#42). Whatever Go or tzdata release computed the values, as at startup.
func TestSetSameZone(t *testing.T) {
	f := newFixture(t)
	r := domaintime.Fingerprint(zone(t, "Europe/Ljubljana"))
	r.TZData, r.Go = "2019a", "go1.20"
	f.setRules(t, r)
	before := f.state(t)
	if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err != nil {
		t.Fatal(err)
	}
	if after := f.state(t); !slices.Equal(before, after) || len(f.store.bulk) != 0 {
		t.Fatalf("the same zone changed %q to %q, AfterBulkWrite calls %q", before, after, f.store.bulk)
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatalf("the lock afterwards: %v", err)
	}
	_ = release()
}

// TestSetSameZoneWithOtherRules: the same zone rebuilds while the values are of other rules, or nothing says of which ones. That is how the zone
// is repaired when the check at startup can't run.
func TestSetSameZoneWithOtherRules(t *testing.T) {
	for name, rules := range map[string]string{
		"other": "", "missing": "DELETE FROM settings WHERE key = 'timezone_rules'",
		"broken": `UPDATE settings SET value = '"x"' WHERE key = 'timezone_rules'`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.staleRules(t)
			if rules != "" {
				if _, err := f.db.Write.ExecContext(t.Context(), rules); err != nil {
					t.Fatal(err)
				}
			}
			gen := f.generation(t)
			if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err != nil {
				t.Fatal(err)
			}
			f.wantLocalTS(t, "Europe/Ljubljana")
			if got, want := f.rules(t), domaintime.Fingerprint(zone(t, "Europe/Ljubljana")); got != want {
				t.Fatalf("timezone_rules = %+v, want %+v", got, want)
			}
			if g := f.generation(t); g != gen+1 || !slices.Equal(f.store.bulk, []persistence.BulkKind{persistence.BulkTimezone}) {
				t.Fatalf("db_generation %d, want %d; AfterBulkWrite calls %q", g, gen+1, f.store.bulk)
			}
		})
	}
}

// TestSetOverABrokenZone: a stored zone that isn't one is replaced, also where its rules are the new zone's.
func TestSetOverABrokenZone(t *testing.T) {
	f := newFixture(t)
	for _, v := range []string{`"Not/AZone"`, `7`} {
		if err := f.store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(v)); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Set(t.Context(), "Europe/Ljubljana"); err != nil {
			t.Fatal(err)
		}
		got, err := f.store.Setting(t.Context(), persistence.SettingTimezone)
		if err != nil || string(got) != `"Europe/Ljubljana"` {
			t.Fatalf("over %s: the zone is %s, %v", v, got, err)
		}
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

// staleRules makes the fixture look computed by a binary with other rules for its zone (Europe/Ljubljana): every
// local_ts follows Tokyo's offsets, and the stored fingerprint is theirs under Ljubljana's name.
func (f fixture) staleRules(t *testing.T) {
	t.Helper()
	tokyo := zone(t, "Asia/Tokyo")
	for _, ts := range times {
		if _, err := f.db.Write.ExecContext(t.Context(), `UPDATE listens SET local_ts = ? WHERE listened_at = ?`,
			domaintime.LocalTS(ts, tokyo), ts); err != nil {
			t.Fatal(err)
		}
	}
	f.setRules(t, domaintime.ZoneRules{
		Zone: "Europe/Ljubljana", Digest: domaintime.Fingerprint(tokyo).Digest, TZData: "2019a", Go: "go1.20",
	})
}

func (f fixture) setRules(t *testing.T, r domaintime.ZoneRules) {
	t.Helper()
	v, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingTimezoneRules, v); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) generation(t *testing.T) int64 {
	t.Helper()
	g, err := f.store.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestEnsureRulesRebuildsStaleRules is the startup half of the M3 review finding (ADR-0014): listens computed with
// other rules for the zone get this binary's local_ts, in one transaction with the new fingerprint and one
// db_generation bump, then ANALYZE.
func TestEnsureRulesRebuildsStaleRules(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	gen := f.generation(t)
	rebuilt, err := f.svc.EnsureRules(t.Context())
	if err != nil || !rebuilt {
		t.Fatalf("EnsureRules = %v, %v; want a rebuild", rebuilt, err)
	}
	f.wantLocalTS(t, "Europe/Ljubljana")
	if got, want := f.rules(t), domaintime.Fingerprint(zone(t, "Europe/Ljubljana")); got != want {
		t.Fatalf("timezone_rules = %+v, want %+v", got, want)
	}
	if g := f.generation(t); g != gen+1 {
		t.Fatalf("db_generation %d, want %d", g, gen+1)
	}
	if !slices.Equal(f.store.bulk, []persistence.BulkKind{persistence.BulkTimezone}) {
		t.Fatalf("AfterBulkWrite calls %q", f.store.bulk)
	}
	log := f.log.String()
	if !strings.Contains(log, `"listens":6`) || !strings.Contains(log, `"old_tzdata":"2019a"`) ||
		!strings.Contains(log, `"tzdata":"`+domaintime.TZDataVersion+`"`) || strings.Contains(log, "Ljubljana") {
		t.Fatalf("log %s: want the count and versions, not the zone", log)
	}
	// The rules are current now: a second start changes nothing.
	f.store.bulk = nil
	before := f.state(t)
	if rebuilt, err := f.svc.EnsureRules(t.Context()); err != nil || rebuilt {
		t.Fatalf("second EnsureRules = %v, %v; want no rebuild", rebuilt, err)
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("current rules changed something")
	}
}

// TestEnsureRulesCurrentRules: rules Same as the binary's write nothing, whatever release computed them.
func TestEnsureRulesCurrentRules(t *testing.T) {
	f := newFixture(t)
	r := domaintime.Fingerprint(zone(t, "Europe/Ljubljana"))
	r.TZData, r.Go = "2019a", "go1.20"
	f.setRules(t, r)
	before := f.state(t)
	if rebuilt, err := f.svc.EnsureRules(t.Context()); err != nil || rebuilt {
		t.Fatalf("EnsureRules = %v, %v; want no rebuild", rebuilt, err)
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("current rules changed something")
	}
}

// TestEnsureRulesMissingOrBrokenRules: no stored fingerprint (a database before this setting), one for another zone
// or one that doesn't decode rebuilds.
func TestEnsureRulesMissingOrBrokenRules(t *testing.T) {
	for name, set := range map[string]func(fixture){
		"missing": func(fixture) {},
		"other zone": func(f fixture) {
			f.setRules(t, domaintime.Fingerprint(zone(t, "Europe/Belgrade")))
		},
		"broken": func(f fixture) {
			if err := f.store.SetSetting(t.Context(), persistence.SettingTimezoneRules, []byte(`"x"`)); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			set(f)
			if rebuilt, err := f.svc.EnsureRules(t.Context()); err != nil || !rebuilt {
				t.Fatalf("EnsureRules = %v, %v; want a rebuild", rebuilt, err)
			}
			if got, want := f.rules(t), domaintime.Fingerprint(zone(t, "Europe/Ljubljana")); got != want {
				t.Fatalf("timezone_rules = %+v, want %+v", got, want)
			}
		})
	}
}

func TestEnsureRulesBusy(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	before := f.state(t)
	if _, err := f.svc.EnsureRules(t.Context()); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("EnsureRules with the lock held: %v, want ErrBusy", err)
	}
	if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
		t.Fatal("a refused rebuild changed something")
	}
}

func TestEnsureRulesFailureKeepsOldState(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	before := f.state(t)
	var during error
	f.store.during = func() error {
		if release, err := f.lock.TryAcquire(); err == nil {
			_ = release()
		} else {
			during = err
		}
		return errors.New("disk full")
	}
	if _, err := f.svc.EnsureRules(t.Context()); err == nil {
		t.Fatal("EnsureRules reported success after its transaction failed")
	}
	if !errors.Is(during, errs.ErrBusy) {
		t.Fatalf("a job lock attempt during the rebuild: %v, want ErrBusy", during)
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

// TestEnsureRulesInvalidZoneSetting: a stored zone that isn't one (a hand-edited database) is an error that doesn't
// quote it, and nothing changes.
func TestEnsureRulesInvalidZoneSetting(t *testing.T) {
	for _, v := range []string{`"Mars/Olympus_Mons"`, `"localtime"`, `42`, `"`} {
		f := newFixture(t)
		if _, err := f.db.Write.ExecContext(t.Context(), `UPDATE settings SET value = ? WHERE key = 'timezone'`, v); err != nil {
			t.Fatal(err)
		}
		before := f.state(t)
		_, err := f.svc.EnsureRules(t.Context())
		if err == nil || strings.Contains(err.Error(), "Mars") || strings.Contains(err.Error(), "localtime") {
			t.Errorf("timezone %s: EnsureRules = %v, want an error that doesn't quote the value", v, err)
		}
		if !slices.Equal(before, f.state(t)) || len(f.store.bulk) != 0 {
			t.Errorf("timezone %s: an invalid zone changed something", v)
		}
	}
}

// TestEnsureRulesStatisticsFailure: the rebuild is committed, so a failed ANALYZE is logged, not returned.
func TestEnsureRulesStatisticsFailure(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	f.store.bulkErr = errors.New("interrupted")
	if rebuilt, err := f.svc.EnsureRules(t.Context()); err != nil || !rebuilt {
		t.Fatalf("EnsureRules = %v, %v; want the committed rebuild", rebuilt, err)
	}
	f.wantLocalTS(t, "Europe/Ljubljana")
	if !strings.Contains(f.log.String(), `"level":"WARN"`) {
		t.Fatalf("log %s: want a warning", f.log.String())
	}
}

// syncBuffer is a bytes.Buffer safe for a goroutine to write while the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestEnsureRulesAtStartupRetries: while another job holds the lock, the startup check waits and retries (the
// failure count grows), then rebuilds once the lock is free.
func TestEnsureRulesAtStartupRetries(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	var log syncBuffer
	f.svc.log = slog.New(slog.NewJSONHandler(&log, nil))
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var failures []int
	done := make(chan error, 1)
	go func() {
		done <- f.svc.EnsureRulesAtStartup(t.Context(), func(n int) time.Duration {
			mu.Lock()
			defer mu.Unlock()
			failures = append(failures, n)
			return time.Millisecond
		})
	}()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		mu.Lock()
		n := len(failures)
		mu.Unlock()
		if n >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no retries while the lock is held")
		}
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("EnsureRulesAtStartup = %v", err)
	}
	f.wantLocalTS(t, "Europe/Ljubljana")
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(failures[:3], []int{1, 2, 3}) {
		t.Fatalf("failure counts %v, want 1, 2, 3, …", failures)
	}
	if !strings.Contains(log.String(), `"msg":"timezone rules check failed, retrying"`) {
		t.Fatalf("log %s: want each failure logged", log.String())
	}
}

// TestEnsureRulesAtStartupStops: shutdown ends the wait between attempts with the context's error, and the lock
// stays the holder's. It cancels only once the wait has begun (delay was called), so the wait itself must stop.
func TestEnsureRulesAtStartupStops(t *testing.T) {
	f := newFixture(t)
	f.staleRules(t)
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waiting := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- f.svc.EnsureRulesAtStartup(ctx, func(int) time.Duration {
			waiting <- struct{}{}
			return time.Hour
		})
	}()
	<-waiting
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("EnsureRulesAtStartup = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("EnsureRulesAtStartup didn't stop waiting")
	}
}

// TestEnsureRulesAtStartupInvalidZone (review): a stored zone that isn't one can't heal by waiting, so each attempt
// logs an error that names the repair; the check keeps retrying, so a repaired zone makes the server ready.
func TestEnsureRulesAtStartupInvalidZone(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Write.ExecContext(t.Context(), `UPDATE settings SET value = '"Mars/Olympus_Mons"' WHERE key = 'timezone'`); err != nil {
		t.Fatal(err)
	}
	var log syncBuffer
	f.svc.log = slog.New(slog.NewJSONHandler(&log, nil))
	attempts := 0
	err := f.svc.EnsureRulesAtStartup(t.Context(), func(int) time.Duration {
		attempts++
		if attempts == 2 { // the admin repairs the zone
			if _, err := f.db.Write.ExecContext(t.Context(), `UPDATE settings SET value = '"Europe/Ljubljana"' WHERE key = 'timezone'`); err != nil {
				t.Error(err)
			}
		}
		return time.Millisecond
	})
	if err != nil || attempts != 2 {
		t.Fatalf("EnsureRulesAtStartup = %v after %d failures, want nil after 2", err, attempts)
	}
	got := log.String()
	if !strings.Contains(got, `"level":"ERROR"`) || !strings.Contains(got, "not ready until") ||
		strings.Contains(got, "Mars") {
		t.Fatalf("log %s: want an error naming the repair, not the value", got)
	}
}

func TestStartupBackoff(t *testing.T) {
	for n, want := range map[int]time.Duration{
		1: time.Second, 2: 2 * time.Second, 6: 32 * time.Second, 7: time.Minute, 100: time.Minute, 1 << 40: time.Minute,
	} {
		if got := StartupBackoff(n); got != want {
			t.Errorf("StartupBackoff(%d) = %s, want %s", n, got, want)
		}
	}
}
