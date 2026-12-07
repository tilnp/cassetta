package check

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/ingest"
	"github.com/tilnp/cassetta/internal/services/settings"
	tzservice "github.com/tilnp/cassetta/internal/services/timezone"
)

const mbid = "0383dadf-2a4e-4d10-a46a-e9e041da8eb3"

// ingested is a database filled through the ingest path: multi-artist credits, title feats, a release, MBIDs, both
// accounts, a re-map whose old credit the cleanup removed.
func ingested(t *testing.T) (*sqlite.Store, *sqlite.DB) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	tz, _ := domaintime.LoadZone("Europe/Ljubljana")
	if err := settings.Seed(t.Context(), s, tz); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "bob"} {
		if _, err := s.CreateAccount(t.Context(), u, u == "alice", time.Unix(0, 0)); err != nil {
			t.Fatal(err)
		}
	}
	in := ingest.NewService(s, slog.New(slog.DiscardHandler))
	raw := func(ts int64, msid, artist, track, release string) listen.Raw {
		return listen.Raw{
			ListenedAt: json.Number(fmt.Sprint(ts)), RecordingMSID: msid, ArtistName: artist,
			TrackName: track, ReleaseName: release, ArtistNames: []string{},
		}
	}
	a := raw(1711846800, "a", "A, B", "T (feat. C)", "R")
	b := raw(1735689600, "b", "A", "U", "")
	b.Mapping = listen.Mapping{RecordingMBID: mbid, MBArtists: []credits.MBArtist{{CreditName: "A", MBID: mbid}}}
	for acc, batch := range map[int64][]listen.Raw{1: {a, b}, 2: {a}} {
		if _, err := in.IngestBatch(t.Context(), acc, listen.OriginAPI, batch); err != nil {
			t.Fatal(err)
		}
	}
	b.Mapping.MBArtists = nil // a re-map: the old credit goes
	if _, err := in.IngestBatch(t.Context(), 1, listen.OriginAPI, []listen.Raw{b}); err != nil {
		t.Fatal(err)
	}
	// serve's start stores the zone's rules (ADR-0014).
	tzs := tzservice.NewService(s, joblock.New(t.TempDir()), slog.New(slog.DiscardHandler))
	if _, err := tzs.EnsureRules(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s, db
}

func run(t *testing.T, s *sqlite.Store) []Violation {
	t.Helper()
	v, err := Run(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func sqlExec(t *testing.T, db *sqlite.DB, stmts ...string) {
	t.Helper()
	for _, q := range stmts {
		if _, err := db.Write.ExecContext(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestRunCleanIngestedDatabase(t *testing.T) {
	s, _ := ingested(t)
	if v := run(t, s); len(v) != 0 {
		t.Fatalf("violations in a database written by ingest: %+v", v)
	}
}

// TestRunGoChecks: the invariants checked in Go, and the order of the report (by name).
func TestRunGoChecks(t *testing.T) {
	s, db := ingested(t)
	sqlExec(t, db,
		"UPDATE listens SET local_ts = local_ts + 1 WHERE id = 2",
		`UPDATE credits SET artist_names = '[ "x" ]' WHERE id = 1`,
		`UPDATE credits SET title_feats = 'not json' WHERE id = 3`, // credit 2 went with the re-map
		`INSERT INTO artists (id, name, created_at) VALUES (99, 'Orphan', 0)`)
	want := []Violation{
		{Invariant: "credit_json", IDs: []int64{1, 3}},
		{Invariant: "local_ts", IDs: []int64{2}},
		{Invariant: "orphan_artist", IDs: []int64{99}},
	}
	if got := run(t, s); !slices.EqualFunc(got, want, func(a, b Violation) bool {
		return a.Invariant == b.Invariant && slices.Equal(a.IDs, b.IDs)
	}) {
		t.Fatalf("%+v, want %+v", got, want)
	}
}

func TestRunBadTimezoneSetting(t *testing.T) {
	for _, v := range []string{`"Mars/Olympus_Mons"`, `"Local"`, `42`, `""`, `"localtime"`, `"Europe/./Ljubljana"`} {
		s, db := ingested(t)
		sqlExec(t, db, "UPDATE settings SET value = '"+v+"' WHERE key = 'timezone'")
		got := run(t, s)
		if len(got) != 1 || got[0].Invariant != "timezone_setting" || len(got[0].IDs) != 0 {
			t.Fatalf("timezone %s: %+v, want a timezone_setting violation", v, got)
		}
	}
}

// TestRunTimezoneRules (ADR-0014): the stored fingerprint must be the binary's for the stored zone; only the release
// versions may differ.
func TestRunTimezoneRules(t *testing.T) {
	lj, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	other := domaintime.Fingerprint(lj)
	other.TZData, other.Go = "2019a", "go1.20"
	otherJSON, _ := json.Marshal(other)
	stale := domaintime.Fingerprint(lj)
	stale.Digest = strings.Repeat("0", 64)
	staleJSON, _ := json.Marshal(stale)
	belgrade, _ := domaintime.LoadZone("Europe/Belgrade")
	otherZone, _ := json.Marshal(domaintime.Fingerprint(belgrade))
	for name, tc := range map[string]struct {
		stmt   string
		broken bool
	}{
		"other releases": {"UPDATE settings SET value = '" + string(otherJSON) + "' WHERE key = 'timezone_rules'", false},
		"missing":        {"DELETE FROM settings WHERE key = 'timezone_rules'", true},
		"other digest":   {"UPDATE settings SET value = '" + string(staleJSON) + "' WHERE key = 'timezone_rules'", true},
		"other zone":     {"UPDATE settings SET value = '" + string(otherZone) + "' WHERE key = 'timezone_rules'", true},
		"not json":       {"UPDATE settings SET value = 'x' WHERE key = 'timezone_rules'", true},
	} {
		t.Run(name, func(t *testing.T) {
			s, db := ingested(t)
			sqlExec(t, db, tc.stmt)
			got := run(t, s)
			if !tc.broken && len(got) != 0 {
				t.Fatalf("%+v, want no violation", got)
			}
			if tc.broken && (len(got) != 1 || got[0].Invariant != "timezone_rules" || len(got[0].IDs) != 0) {
				t.Fatalf("%+v, want a timezone_rules violation", got)
			}
		})
	}
}

// TestRunMissingTimezoneSetting (review): a missing setting is a broken invariant, reported with the others, not an
// error that hides them.
func TestRunMissingTimezoneSetting(t *testing.T) {
	s, db := ingested(t)
	sqlExec(t, db, "DELETE FROM settings WHERE key = 'timezone'",
		`INSERT INTO artists (id, name, created_at) VALUES (99, 'Orphan', 0)`)
	got := run(t, s)
	if len(got) != 2 || got[0].Invariant != "orphan_artist" || got[1].Invariant != "timezone_setting" {
		t.Fatalf("%+v, want orphan_artist and timezone_setting", got)
	}
}
