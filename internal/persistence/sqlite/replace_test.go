package sqlite_test

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// fillArtists adds n artists named prefix and a number, each name about 1 KiB, so that a few thousand fill several steps of a
// copy.
func fillArtists(t *testing.T, db *sqlite.DB, prefix string, n int) {
	t.Helper()
	exec(t, db, fmt.Sprintf(`WITH RECURSIVE i(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM i WHERE n < %d)
		INSERT INTO artists (name, created_at) SELECT '%s' || n || '%s', 0 FROM i`, n, prefix, strings.Repeat("x", 1000)))
}

// artistsNamed is how many artists' names start with prefix.
func artistsNamed(t *testing.T, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, prefix string,
) int {
	t.Helper()
	var n int
	if err := q.QueryRowContext(t.Context(), `SELECT count(*) FROM artists WHERE name LIKE ? || '%'`, prefix).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// safetyPath is a path for the safety copy, in a folder of its own.
func safetyPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "before-restore.db")
}

// brokenBesidesFiller is violations without the artists fillArtists adds, which no listen names.
func brokenBesidesFiller(t *testing.T, db *sqlite.DB) map[string][]int64 {
	t.Helper()
	got := violations(t, db)
	delete(got, "orphan_artist")
	return got
}

// TestReplace: the live database becomes a copy of the other one. The pools that are open see it without being opened again,
// a reader keeps the snapshot it has, and the live database takes writes afterwards (ADR-0003, ADR-0019).
func TestReplace(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	fillArtists(t, live, "old", 3000)
	fillArtists(t, fresh, "new", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())

	reader, err := live.Read.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Rollback() }()
	if n := artistsNamed(t, reader, "old"); n != 3000 {
		t.Fatalf("before: %d old artists, want 3000", n)
	}
	steps := 0
	sqlite.SetAfterCopy(s, func(what string, _ int) {
		if what != "swap" {
			return
		}
		steps++
		if n := artistsNamed(t, live.Read, "old"); steps == 1 && n != 3000 {
			t.Errorf("during the copy another reader sees %d old artists, want 3000", n)
		}
	})

	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	if steps < 2 {
		t.Fatalf("copied in %d steps: too little data to test it", steps)
	}
	if n := artistsNamed(t, reader, "old"); n != 3000 {
		t.Errorf("the open snapshot has %d old artists after the swap, want 3000", n)
	}
	for name, pool := range map[string]*sql.DB{"read": live.Read, "write": live.Write} {
		if o, n := artistsNamed(t, pool, "old"), artistsNamed(t, pool, "new"); o != 0 || n != 5000 {
			t.Errorf("the %s pool sees %d old and %d new artists, want 0 and 5000", name, o, n)
		}
	}
	exec(t, live, `INSERT INTO artists (name, created_at) VALUES ('later', 0)`)
	if n := artistsNamed(t, live.Read, "later"); n != 1 {
		t.Errorf("a write after the swap isn't seen: %d", n)
	}
	var mode, integrity string
	if err := live.Write.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal mode %q, %v; want wal", mode, err)
	}
	if err := live.Write.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Errorf("integrity %q, %v", integrity, err)
	}
	if n := artistsNamed(t, fresh.Read, "later"); n != 0 {
		t.Error("the source took the live database's write")
	}
}

// TestReplaceCanceled: a shutdown between two steps leaves the old data, and the writer free for the next write.
func TestReplaceCanceled(t *testing.T) {
	live, fresh := catalogFixture(t), migrated(t)
	fillArtists(t, live, "old", 100)
	fillArtists(t, fresh, "new", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	left := 0
	sqlite.SetAfterCopy(s, func(what string, remaining int) {
		if what == "swap" {
			left = remaining
			cancel()
		}
	})

	if err := sqlite.Replace(ctx, s, fresh, safetyPath(t)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Replace = %v, want context.Canceled", err)
	}
	if left == 0 {
		t.Fatal("the copy was already complete")
	}
	if o, n := artistsNamed(t, live.Read, "old"), artistsNamed(t, live.Read, "new"); o != 100 || n != 0 {
		t.Errorf("%d old and %d new artists, want 100 and 0", o, n)
	}
	if got := brokenBesidesFiller(t, live); len(got) != 0 {
		t.Errorf("violations: %v", got)
	}
	exec(t, live, `INSERT INTO artists (name, created_at) VALUES ('later', 0)`)

	sqlite.SetAfterCopy(s, nil)
	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatalf("a second try: %v", err)
	}
	if n := artistsNamed(t, live.Read, "new"); n != 5000 {
		t.Errorf("after the second try: %d new artists, want 5000", n)
	}
}

// replaceEnv names the folder in which this test binary, started again, replaces live.db by fresh.db (TestReplaceKilled);
// replaceStopEnv is the step after which it stops: "first" or "last".
const (
	replaceEnv     = "CASSETTA_TEST_REPLACE_DIR"
	replaceStopEnv = "CASSETTA_TEST_REPLACE_STOP"
)

func TestMain(m *testing.M) {
	if dir := os.Getenv(replaceEnv); dir != "" {
		if err := replaceAndHang(dir, os.Getenv(replaceStopEnv)); err != nil {
			fmt.Println(err)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// replaceAndHang prints "stopped" after the step it stops at, and waits there to be killed.
func replaceAndHang(dir, stop string) error {
	ctx := context.Background()
	live, err := sqlite.Open(ctx, filepath.Join(dir, "live.db"))
	if err != nil {
		return err
	}
	fresh, err := sqlite.Open(ctx, filepath.Join(dir, "fresh.db"))
	if err != nil {
		return err
	}
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	sqlite.SetAfterCopy(s, func(what string, remaining int) {
		if what != "swap" || stop == "last" && remaining > 0 {
			return
		}
		fmt.Println("stopped")
		select {}
	})
	return sqlite.Replace(ctx, s, fresh, filepath.Join(dir, "before-restore.db"))
}

// openMigrated opens the database file at path with this version's schema.
func openMigrated(t *testing.T, path string) *sqlite.DB {
	t.Helper()
	db, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	return db
}

// TestReplaceKilled: a process killed in the middle of the copy leaves the old database, one killed right after the last step
// the new one; never a mix.
func TestReplaceKilled(t *testing.T) {
	for stop, want := range map[string]struct{ old, fresh int }{"first": {100, 0}, "last": {0, 5000}} {
		t.Run(stop, func(t *testing.T) {
			dir := t.TempDir()
			live := openMigrated(t, filepath.Join(dir, "live.db"))
			fresh := openMigrated(t, filepath.Join(dir, "fresh.db"))
			fillCatalog(t, live)
			fillArtists(t, live, "old", 100)
			fillArtists(t, fresh, "new", 5000)
			exec(t, live, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"live"'), ('admin_credential', '"live"')`)
			exec(t, fresh, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"fresh"')`)
			if err := errors.Join(live.Close(), fresh.Close()); err != nil {
				t.Fatal(err)
			}

			cmd := osexec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") //nolint:gosec // re-runs this test binary as the helper
			cmd.Env = append(os.Environ(), replaceEnv+"="+dir, replaceStopEnv+"="+stop)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			line, _ := bufio.NewReader(out).ReadString('\n')
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if line != "stopped\n" {
				t.Fatalf("the helper: %q", line)
			}
			wal, err := os.Stat(filepath.Join(dir, "live.db-wal"))
			if err != nil || wal.Size() < 1<<20 {
				t.Fatalf("the write-ahead log holds nothing of the copy: %v, %v", wal, err)
			}

			live = openMigrated(t, filepath.Join(dir, "live.db"))
			if o, n := artistsNamed(t, live.Read, "old"), artistsNamed(t, live.Read, "new"); o != want.old || n != want.fresh {
				t.Errorf("%d old and %d new artists, want %d and %d", o, n, want.old, want.fresh)
			}
			if got := queryStrings(t, live, `SELECT value FROM settings WHERE key LIKE 'admin_%' ORDER BY key`); !slices.Equal(got, []string{`"live"`, `"live"`}) {
				t.Errorf("the password's settings are %v, want the live ones, whichever database it is", got)
			}
			if got := brokenBesidesFiller(t, live); len(got) != 0 {
				t.Errorf("violations: %v", got)
			}
			var integrity string
			if err := live.Write.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
				t.Errorf("integrity %q, %v", integrity, err)
			}
		})
	}
}

// TestReplaceGeneration: the restored data has a generation neither database had, so no cached statistic of the old data
// is taken for one of the new (ADR-0013). Covers computed for the restored data stay current; others stay due.
func TestReplaceGeneration(t *testing.T) {
	for name, tc := range map[string]struct {
		live, fresh, covers string // "" is unset
		want, wantCovers    string
	}{
		"the live one is higher":  {live: "7", fresh: "2", covers: "2", want: "8", wantCovers: "8"},
		"the fresh one is higher": {live: "2", fresh: "9", covers: "9", want: "10", wantCovers: "10"},
		"equal":                   {live: "4", fresh: "4", covers: "4", want: "5", wantCovers: "5"},
		"neither has one":         {want: "1"},
		"covers of older data":    {live: "7", fresh: "3", covers: "2", want: "8", wantCovers: "2"},
	} {
		t.Run(name, func(t *testing.T) {
			live, fresh := migrated(t), migrated(t)
			set := func(db *sqlite.DB, key, value string) {
				if value != "" {
					exec(t, db, `INSERT OR REPLACE INTO settings (key, value) VALUES ('`+key+`', '`+value+`')`)
				}
			}
			set(live, "db_generation", tc.live)
			set(live, "covers_generation", tc.live)
			set(fresh, "db_generation", tc.fresh)
			set(fresh, "covers_generation", tc.covers)
			if err := sqlite.Replace(t.Context(), sqlite.NewStore(live, sqlite.EmbeddedMigrations()), fresh, safetyPath(t)); err != nil {
				t.Fatal(err)
			}
			get := func(key string) string {
				return strings.Join(queryStrings(t, live, `SELECT value FROM settings WHERE key = ?`, key), ",")
			}
			if g, c := get("db_generation"), get("covers_generation"); g != tc.want || c != tc.wantCovers {
				t.Errorf("db_generation %q, covers_generation %q; want %q, %q", g, c, tc.want, tc.wantCovers)
			}
		})
	}
}

// TestReplaceKeepsSessions: whoever is signed in stays so, one who signed out before the swap stays out, and the password's
// hash and fingerprint stay the ones these sessions belong to. What the fresh database had of either is gone (ADR-0015).
func TestReplaceKeepsSessions(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	s, f := sqlite.NewStore(live, sqlite.EmbeddedMigrations()), sqlite.NewStore(fresh, sqlite.EmbeddedMigrations())
	at := time.Unix(1_700_000_000, 0)
	kept, signedOut, foreign := newSession("kept", at), newSession("signed out", at), newSession("foreign", at)
	kept.LastSeenAt = kept.CreatedAt.Add(time.Hour)
	for _, err := range []error{
		sqlite.PlantSession(t.Context(), s, kept),
		sqlite.PlantSession(t.Context(), s, signedOut),
		sqlite.PlantSession(t.Context(), f, signedOut),
		sqlite.PlantSession(t.Context(), f, foreign),
		s.SetSetting(t.Context(), persistence.SettingAdminCredential, json.RawMessage(`"live"`)),
		f.SetSetting(t.Context(), persistence.SettingAdminCredential, json.RawMessage(`"fresh"`)),
		s.SetSetting(t.Context(), persistence.SettingAdminPasswordHash, json.RawMessage(`"live hash"`)),
		f.SetSetting(t.Context(), persistence.SettingAdminPasswordHash, json.RawMessage(`"fresh hash"`)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := s.DeleteSession(t.Context(), signedOut.TokenHash); err != nil || !ok {
		t.Fatalf("sign out: %v, %v", ok, err)
	}

	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	got, err := s.SessionByHash(t.Context(), kept.TokenHash)
	if err != nil || !got.CreatedAt.Equal(kept.CreatedAt) || !got.ExpiresAt.Equal(kept.ExpiresAt) || !got.LastSeenAt.Equal(kept.LastSeenAt) {
		t.Errorf("the session is %+v, %v; want %+v", got, err, kept)
	}
	if n := count(t, live, "sessions"); n != 1 {
		t.Errorf("%d sessions, want only the one signed in", n)
	}
	if v, err := s.Setting(t.Context(), persistence.SettingAdminCredential); err != nil || string(v) != `"live"` {
		t.Errorf("admin_credential %s, %v; want the live one", v, err)
	}
	if v, err := s.Setting(t.Context(), persistence.SettingAdminPasswordHash); err != nil || string(v) != `"live hash"` {
		t.Errorf("admin_password_hash %s, %v; want the live one", v, err)
	}
}

// TestReplaceKeepsTheSetupClosed: a restore on the setup page replaces a database that has a password but no account with one that has no password.
// At no moment is it a new installation, where the setup code would set another password (ADR-0015).
func TestReplaceKeepsTheSetupClosed(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	fillArtists(t, fresh, "new", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	h, another := newHash(t, "a password"), newHash(t, "another password")
	if _, err := s.SetPassword(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	closed := func(when string) {
		if needed, err := s.PasswordNeeded(t.Context()); err != nil || needed {
			t.Errorf("%s: PasswordNeeded = %t, %v; want false", when, needed, err)
		}
	}
	steps := 0
	waiting := make(chan error, 1)
	sqlite.SetAfterCopy(s, func(what string, _ int) {
		if what != "swap" {
			return
		}
		if steps++; steps == 1 { // it waits for the writer, and gets it right after the swap
			go func() { waiting <- s.CreatePassword(t.Context(), another, newSession("a", time.Unix(1, 0))) }()
		}
		closed("during the swap")
	})
	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	if steps < 2 {
		t.Fatalf("swapped in %d steps: too little data to test it", steps)
	}
	closed("after it")
	if err := <-waiting; !errors.Is(err, errs.ErrConflict) {
		t.Errorf("a first password during the swap: %v, want ErrConflict", err)
	}
	if got, err := s.Password(t.Context()); err != nil || got.Encode() != h.Encode() {
		t.Errorf("another password after the swap: %v", err)
	}
}

// A password changed while a restore runs is never lost (ADR-0015): one stored before the swap is carried over, and one that comes during the swap waits
// for it, finds its session there and is stored in the new database.
func TestReplaceBesideAPasswordChange(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	first, second, third := newHash(t, "first"), newHash(t, "second"), newHash(t, "third")
	if _, err := s.SetPassword(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.PlantSession(t.Context(), s, newSession("a", time.Unix(1, 0))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChangePassword(t.Context(), tokenHash("a"), first, second, newSession("b", time.Unix(1, 0))); err != nil {
		t.Fatal(err)
	}
	waiting := make(chan error, 1)
	begun := false
	sqlite.SetAfterCopy(s, func(what string, _ int) {
		if what == "swap" && !begun {
			begun = true
			go func() {
				_, err := s.ChangePassword(t.Context(), tokenHash("b"), second, third, newSession("c", time.Unix(1, 0)))
				waiting <- err
			}()
			select {
			case err := <-waiting:
				t.Errorf("the change ended during the swap: %v", err)
				waiting <- err
			case <-time.After(50 * time.Millisecond):
			}
			if h, err := s.Password(t.Context()); err != nil || h.Encode() != second.Encode() {
				t.Errorf("the password during the swap: %v; want the one before it", err)
			}
		}
	})
	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; err != nil || !begun {
		t.Fatalf("the change after the swap: %v", err)
	}
	if h, err := s.Password(t.Context()); err != nil || h.Encode() != third.Encode() {
		t.Errorf("the password after the restore isn't the last one: %v", err)
	}
	if sessionExists(t, s, "a") || sessionExists(t, s, "b") || !sessionExists(t, s, "c") {
		t.Error("want the last session alone")
	}
}

// TestReplaceWithoutCredential: a live database without a password's hash or fingerprint takes none from the other one.
func TestReplaceWithoutCredential(t *testing.T) {
	live, fresh := migrated(t), migrated(t)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	exec(t, fresh, `INSERT INTO settings (key, value) VALUES ('admin_credential', '"fresh"'), ('admin_password_hash', '"fresh"')`)
	if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{persistence.SettingAdminCredential, persistence.SettingAdminPasswordHash} {
		if v, err := s.Setting(t.Context(), key); !errors.Is(err, errs.ErrNotFound) {
			t.Errorf("%s %s, %v; want none", key, v, err)
		}
	}
}

// dirNames lists the files in the folder of path.
func dirNames(t *testing.T, path string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// TestSafetyCopy: the replaced database is kept as a file of its own that only its owner can read, in place of the previous
// copy, and works as a database again (ADR-0019).
func TestSafetyCopy(t *testing.T) {
	live, fresh := catalogFixture(t), migrated(t)
	fillArtists(t, live, "old", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	path := safetyPath(t)
	if err := os.WriteFile(path, []byte("the previous copy"), 0o644); err != nil { //nolint:gosec // readable, to see that the new one isn't
		t.Fatal(err)
	}
	if err := sqlite.PlantSession(t.Context(), s, newSession("a", time.Unix(1_700_000_000, 0))); err != nil {
		t.Fatal(err)
	}
	steps := 0
	sqlite.SetAfterCopy(s, func(what string, _ int) {
		if what != "safety copy" {
			return
		}
		steps++
		if b, err := os.ReadFile(path); err != nil || string(b) != "the previous copy" { //nolint:gosec // the test's own path
			t.Errorf("the previous copy was touched before the new one was complete: %v", err)
		}
	})
	if err := sqlite.Replace(t.Context(), s, fresh, path); err != nil {
		t.Fatal(err)
	}
	if steps < 2 {
		t.Fatalf("copied in %d steps: too little data to test it", steps)
	}
	if names := dirNames(t, path); len(names) != 1 {
		t.Errorf("files left: %v, want only the copy", names)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v; want 0600", fi.Mode(), err)
	}

	kept, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = kept.Close() })
	if o, l, se := artistsNamed(t, kept.Read, "old"), count(t, kept, "listens"), count(t, kept, "sessions"); o != 5000 || l != 2 || se != 1 {
		t.Errorf("the copy has %d artists, %d listens and %d sessions; want 5000, 2 and 1", o, l, se)
	}
	if ok, err := sqlite.NewStore(kept, sqlite.EmbeddedMigrations()).MigrationsCurrent(t.Context()); err != nil || !ok {
		t.Errorf("its schema: current %v, %v", ok, err)
	}
	if got := brokenBesidesFiller(t, kept); len(got) != 0 {
		t.Errorf("violations: %v", got)
	}
	if n := count(t, live, "listens"); n != 0 {
		t.Errorf("the live database still has %d listens", n)
	}
}

// TestSafetyCopyFails: without a complete safety copy nothing is replaced, and the previous one stays.
func TestSafetyCopyFails(t *testing.T) {
	for name, tc := range map[string]struct {
		path   func(t *testing.T) string
		cancel bool
	}{
		"canceled": {safetyPath, true},
		"no folder": {func(t *testing.T) string {
			t.Helper()
			return filepath.Join(t.TempDir(), "missing", "before-restore.db")
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			live, fresh := catalogFixture(t), migrated(t)
			fillArtists(t, live, "old", 5000)
			s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			path := tc.path(t)
			if tc.cancel {
				if err := os.WriteFile(path, []byte("the previous copy"), 0o600); err != nil {
					t.Fatal(err)
				}
				sqlite.SetAfterCopy(s, func(string, int) { cancel() })
			}
			if err := sqlite.Replace(ctx, s, fresh, path); err == nil {
				t.Fatal("replaced without a safety copy")
			}
			if n := count(t, live, "listens"); n != 2 {
				t.Errorf("the live database has %d listens, want its 2", n)
			}
			if tc.cancel {
				if names := dirNames(t, path); len(names) != 1 {
					t.Errorf("files left: %v", names)
				}
				if b, err := os.ReadFile(path); err != nil || string(b) != "the previous copy" { //nolint:gosec // the test's own path
					t.Errorf("the previous copy: %q, %v", b, err)
				}
			}
			exec(t, live, `INSERT INTO artists (name, created_at) VALUES ('later', 0)`) // the writer is free
		})
	}
}

// TestSafetyCopyAfterACrash: what a crash left of an unfinished copy doesn't get into the way or into the new one.
func TestSafetyCopyAfterACrash(t *testing.T) {
	live, fresh := catalogFixture(t), migrated(t)
	path := safetyPath(t)
	for _, suffix := range []string{".tmp", ".tmp-journal"} {
		if err := os.WriteFile(path+suffix, []byte("half a page"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := sqlite.Replace(t.Context(), sqlite.NewStore(live, sqlite.EmbeddedMigrations()), fresh, path); err != nil {
		t.Fatal(err)
	}
	if names := dirNames(t, path); len(names) != 1 || names[0] != "before-restore.db" {
		t.Errorf("files: %v, want only the copy", names)
	}
}

// TestSafetyCopyOfAFailedSwap: a restore that changes nothing doesn't cost the copy of what an earlier one replaced.
func TestSafetyCopyOfAFailedSwap(t *testing.T) {
	live, fresh := catalogFixture(t), migrated(t)
	fillArtists(t, fresh, "new", 5000)
	s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
	path := safetyPath(t)
	if err := os.WriteFile(path, []byte("the previous copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sqlite.SetAfterCopy(s, func(what string, _ int) {
		if what != "swap" {
			return
		}
		if names := dirNames(t, path); !slices.Equal(names, []string{"before-restore.db", "before-restore.db.new"}) {
			t.Errorf("during the swap: %q, want the new copy complete beside the previous one", names)
		}
		cancel()
	})
	if err := sqlite.Replace(ctx, s, fresh, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("Replace = %v, want context.Canceled", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "the previous copy" || len(dirNames(t, path)) != 1 { //nolint:gosec // the test's own path
		t.Errorf("the previous copy: %.20q, %v; files %q", b, err, dirNames(t, path))
	}
}

// TestSafetyCopyThatFailsAtItsEnd: nor does one whose own copy can't be finished, here since its folder can't be synced.
func TestSafetyCopyThatFailsAtItsEnd(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may open every folder")
	}
	live, fresh := catalogFixture(t), migrated(t)
	path := safetyPath(t)
	if err := os.WriteFile(path, []byte("the previous copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o300); err != nil { //nolint:gosec // a folder
		t.Fatal(err)
	}
	err := sqlite.Replace(t.Context(), sqlite.NewStore(live, sqlite.EmbeddedMigrations()), fresh, path)
	if err2 := os.Chmod(dir, 0o700); err2 != nil { //nolint:gosec // a folder, to be listed and deleted
		t.Fatal(err2)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Replace = %v, want the folder's error", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "the previous copy" || len(dirNames(t, path)) != 1 { //nolint:gosec // the test's own path
		t.Errorf("the previous copy: %.20q, %v; files %q", b, err, dirNames(t, path))
	}
}

// TestSafetyCopyOfAKilledSwap: a copy whose swap may have been committed takes its place before the next one is made.
func TestSafetyCopyOfAKilledSwap(t *testing.T) {
	live, fresh := migrated(t), catalogFixture(t) // without an account, so this swap makes none itself
	path := safetyPath(t)
	for name, data := range map[string]string{path: "older", path + ".new": "newer"} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := sqlite.Replace(t.Context(), sqlite.NewStore(live, sqlite.EmbeddedMigrations()), fresh, path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "newer" || len(dirNames(t, path)) != 1 { //nolint:gosec // the test's own path
		t.Errorf("the copy: %q, %v; files %q", b, err, dirNames(t, path))
	}
}

// TestReplaceGivesTheLogBack: the write-ahead log held the whole new database. It doesn't stay that large, also when a reader kept it from
// being emptied at once, or when the swap failed.
func TestReplaceGivesTheLogBack(t *testing.T) {
	swap := func(t *testing.T, during func(cancel func(), live *sqlite.DB)) (*sqlite.DB, string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "live.db")
		live, fresh := openMigrated(t, path), migrated(t)
		fillArtists(t, fresh, "new", 5000)
		exec(t, fresh, "CREATE TABLE filler (b BLOB)", "INSERT INTO filler VALUES (zeroblob(80000000))") // more than the log may keep
		s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		sqlite.SetAfterCopy(s, func(string, int) { during(cancel, live) })
		_ = sqlite.Replace(ctx, s, fresh, safetyPath(t))
		return live, path + "-wal"
	}
	t.Run("a reader", func(t *testing.T) {
		var tx *sql.Tx
		live, wal := swap(t, func(_ func(), live *sqlite.DB) {
			if tx != nil {
				return
			}
			var err error
			if tx, err = live.Read.BeginTx(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			_ = artistsNamed(t, tx, "old")
		})
		if size(t, wal) < 80_000_000 {
			t.Fatal("the reader didn't hold the log")
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		for range 3 { // a write moves the log's pages, the next one starts it again
			exec(t, live, `INSERT INTO artists (name, created_at) VALUES ('later', 0)`)
		}
		if n := size(t, wal); n > 64<<20 {
			t.Errorf("the log still has %d bytes", n)
		}
	})
	t.Run("a failed swap", func(t *testing.T) {
		steps := 0
		live, wal := swap(t, func(cancel func(), _ *sqlite.DB) {
			if steps++; steps == 15 {
				cancel()
			}
		})
		if n := artistsNamed(t, live.Read, "new"); n != 0 || steps != 15 {
			t.Fatalf("%d new artists after %d steps: the swap didn't fail", n, steps)
		}
		if n := size(t, wal); n > 1<<20 {
			t.Errorf("the log still has %d bytes", n)
		}
	})
}

// TestNoSafetyCopyWithoutAccount: an installation that wasn't set up has nothing to keep, and the copy of an earlier restore
// is worth more than an empty one.
func TestNoSafetyCopyWithoutAccount(t *testing.T) {
	live, fresh := migrated(t), catalogFixture(t)
	path := safetyPath(t)
	if err := os.WriteFile(path, []byte("the previous copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sqlite.Replace(t.Context(), sqlite.NewStore(live, sqlite.EmbeddedMigrations()), fresh, path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "the previous copy" { //nolint:gosec // the test's own path
		t.Errorf("the previous copy: %q, %v", b, err)
	}
	if n := count(t, live, "listens"); n != 2 {
		t.Errorf("%d listens after the restore, want 2", n)
	}
}

// size is the size of a file, 0 when there is none.
func size(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// TestReplaceNeedsSpace: a swap writes the safety copy, the write-ahead log with all of the new database, and what the live file
// grows by. With less free space than that it is refused before it writes anything, whether the new database is
// smaller or larger than the old one.
func TestReplaceNeedsSpace(t *testing.T) {
	for name, tc := range map[string]struct{ old, fresh int }{"larger": {2000, 6000}, "smaller": {6000, 2000}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			livePath, path := filepath.Join(dir, "live.db"), filepath.Join(dir, "before-restore.db")
			live, fresh := openMigrated(t, livePath), migrated(t)
			fillCatalog(t, live)
			fillArtists(t, live, "old", tc.old)
			fillArtists(t, fresh, "new", tc.fresh)
			exec(t, live, "PRAGMA wal_checkpoint(TRUNCATE)")
			s := sqlite.NewStore(live, sqlite.EmbeddedMigrations())
			before := size(t, livePath)

			sqlite.SetFreeSpace(s, 1<<20)
			if err := sqlite.Replace(t.Context(), s, fresh, path); !errors.Is(err, errs.ErrNotEnoughSpace) {
				t.Fatalf("Replace with 1 MiB free = %v, want ErrNotEnoughSpace", err)
			}
			if o, n := artistsNamed(t, live.Read, "old"), artistsNamed(t, live.Read, "new"); o != tc.old || n != 0 {
				t.Errorf("%d old and %d new artists, want %d and 0", o, n, tc.old)
			}
			if names := dirNames(t, path); slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(n, "before") }) {
				t.Errorf("a safety copy was begun: %v", names)
			}

			// What it writes, measured: the log just before it is moved into the live file, that file afterwards, and the copy.
			sqlite.SetFreeSpace(s, 1<<40)
			var wal int64
			sqlite.SetAfterCopy(s, func(what string, _ int) {
				if what == "swap" {
					wal = size(t, livePath+"-wal")
				}
			})
			if err := sqlite.Replace(t.Context(), s, fresh, path); err != nil {
				t.Fatal(err)
			}
			if left := size(t, livePath+"-wal"); left != 0 {
				t.Errorf("the write-ahead log still has %d bytes", left)
			}
			used := wal + size(t, path) + max(0, size(t, livePath)-before)
			t.Logf("live %d, used %d (log %d, copy %d)", before, used, wal, size(t, path))

			// The same swap again, from the same start.
			again := openMigrated(t, filepath.Join(t.TempDir(), "live.db"))
			fillCatalog(t, again)
			fillArtists(t, again, "old", tc.old)
			exec(t, again, "PRAGMA wal_checkpoint(TRUNCATE)")
			s = sqlite.NewStore(again, sqlite.EmbeddedMigrations())
			sqlite.SetFreeSpace(s, used)
			if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); !errors.Is(err, errs.ErrNotEnoughSpace) {
				t.Errorf("Replace with just what it writes free = %v, want ErrNotEnoughSpace: it must leave some", err)
			}
			sqlite.SetFreeSpace(s, used+used/10+sqlite.SpaceReserve)
			if err := sqlite.Replace(t.Context(), s, fresh, safetyPath(t)); err != nil {
				t.Errorf("Replace with a tenth more and the reserve: %v", err)
			}
		})
	}
}
