package sqlite_test

import (
	"context"
	sqldriver "database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	driver "modernc.org/sqlite"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// duringWrite runs inside a statement whose trigger calls the SQL function cassetta_test_during_write.
var duringWrite atomic.Pointer[func()]

var registerDuringWrite = sync.OnceValue(func() error {
	return driver.RegisterScalarFunction("cassetta_test_during_write", 0,
		func(*driver.FunctionContext, []sqldriver.Value) (sqldriver.Value, error) {
			if f := duringWrite.Load(); f != nil {
				(*f)()
			}
			return int64(0), nil
		})
})

// callsBack is the body of a trigger that runs duringWrite.
const callsBack = ` BEGIN SELECT cassetta_test_during_write(); END`

// A request's write waits for the writer only as long as its context lives, but once it has the writer it is finished: an
// error means that nothing was stored (ADR-0015).
func TestAWriteThatHasTheWriterIsFinished(t *testing.T) {
	if err := registerDuringWrite(); err != nil { // before the databases are opened
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	h := newHash(t, "a password")
	for name, c := range map[string]struct {
		trigger string
		write   func(ctx context.Context, s *sqlite.Store) error
		stored  string // a query that is 1 once the write is stored
	}{
		"SetSetting": {
			"CREATE TRIGGER during AFTER INSERT ON settings",
			func(ctx context.Context, s *sqlite.Store) error { return s.SetSetting(ctx, "k", json.RawMessage(`1`)) },
			"SELECT count(*) FROM settings WHERE key = 'k'",
		},
		"SetSettings": {
			"CREATE TRIGGER during AFTER INSERT ON settings",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.SetSettings(ctx, map[string]json.RawMessage{"k": json.RawMessage(`1`)})
			},
			"SELECT count(*) FROM settings WHERE key = 'k'",
		},
		"WriteShort": {
			"CREATE TRIGGER during AFTER INSERT ON settings",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.WriteShort(ctx, func(ctx context.Context, tx persistence.Tx) error {
					return tx.SetSetting(ctx, "k", json.RawMessage(`1`))
				})
			},
			"SELECT count(*) FROM settings WHERE key = 'k'",
		},
		"StartSession": {
			"CREATE TRIGGER during AFTER INSERT ON sessions WHEN NEW.token_hash <> x'" + hex.EncodeToString(tokenHash("a")) + "'",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.StartSession(ctx, newSession("b", now), tokenHash("a"), h)
			},
			"SELECT count(*) FROM sessions WHERE token_hash = x'" + hex.EncodeToString(tokenHash("b")) + "'",
		},
		"DeleteExpiredSessions": {
			"CREATE TRIGGER during AFTER DELETE ON sessions",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.DeleteExpiredSessions(ctx, now, now)
			},
			"SELECT count(*) = 0 FROM sessions",
		},
		"DeleteSession": {
			"CREATE TRIGGER during AFTER DELETE ON sessions",
			func(ctx context.Context, s *sqlite.Store) error {
				_, err := s.DeleteSession(ctx, tokenHash("a"))
				return err
			},
			"SELECT count(*) = 0 FROM sessions",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				db := openTemp(t)
				if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
					t.Fatal(err)
				}
				s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
				if _, err := s.SetPassword(t.Context(), h); err != nil {
					t.Fatal(err)
				}
				if err := sqlite.PlantSession(t.Context(), s, newSession("a", now)); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Write.ExecContext(t.Context(), c.trigger+callsBack); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				during := func() {
					cancel()
					synctest.Wait() // the end of the context has reached everything that follows it
				}
				duringWrite.Store(&during)
				defer duringWrite.Store(nil)
				err := c.write(ctx, s)
				if ctx.Err() == nil {
					t.Fatal("the trigger didn't run: this tests nothing")
				}
				var stored int
				if qerr := db.Read.QueryRowContext(t.Context(), c.stored).Scan(&stored); qerr != nil {
					t.Fatal(qerr)
				}
				if err != nil || stored != 1 {
					t.Fatalf("the write = %v, stored = %d; want it finished", err, stored)
				}
			})
		})
	}
}

// The writer can be free here and still be held elsewhere: another process on the same file (an operator's sqlite3) has
// SQLite's write lock. That wait ends with the context too, not only with busy_timeout.
func TestAWriteWaitsForAnotherProcessOnlyAsLongAsItsContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cassetta.db")
	open := func() *sqlite.DB {
		db, err := sqlite.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	db, other := open(), open()
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	lock, err := other.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = s.SetSetting(ctx, "k", json.RawMessage(`1`))
	if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || took > 2*time.Second {
		t.Errorf("the write = %v after %v, want its context's end at once", err, took)
	}
	// A longer wait ends with busy_timeout: as the end of any wait for the writer, that is no failure of the server.
	if _, err := db.Write.ExecContext(t.Context(), "PRAGMA busy_timeout = 50"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(t.Context(), "k", json.RawMessage(`1`)); !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("the write after busy_timeout = %v, want ErrUnavailable", err)
	}
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(t.Context(), "k", json.RawMessage(`2`)); err != nil {
		t.Fatalf("a write after the lock is gone: %v", err)
	}
}
