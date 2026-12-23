package sqlite_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// slowTrigger makes a statement on a table take some 20 ms (a second under the race detector): long enough for its context
// to end meanwhile.
const slowTrigger = ` BEGIN SELECT (WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100000) SELECT max(i) FROM n); END`

// A request's write waits for the writer only as long as its context lives, but once it has the writer it is finished: an
// error means that nothing was stored (ADR-0015).
func TestAWriteThatHasTheWriterIsFinished(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for name, c := range map[string]struct {
		trigger string
		write   func(ctx context.Context, s *sqlite.Store) error
		stored  string // a query that is 1 once the write is stored
	}{
		"SetSetting": {
			"CREATE TRIGGER slow AFTER INSERT ON settings",
			func(ctx context.Context, s *sqlite.Store) error { return s.SetSetting(ctx, "k", json.RawMessage(`1`)) },
			"SELECT count(*) FROM settings WHERE key = 'k'",
		},
		"SetSettings": {
			"CREATE TRIGGER slow AFTER INSERT ON settings",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.SetSettings(ctx, map[string]json.RawMessage{"k": json.RawMessage(`1`)})
			},
			"SELECT count(*) FROM settings WHERE key = 'k'",
		},
		"StartSession": {
			"CREATE TRIGGER slow AFTER INSERT ON sessions WHEN NEW.token_hash <> x'" + hex.EncodeToString(tokenHash("a")) + "'",
			func(ctx context.Context, s *sqlite.Store) error {
				return s.StartSession(ctx, newSession("b", now), tokenHash("a"), persistence.Expired{})
			},
			"SELECT count(*) = 1 FROM sessions",
		},
		"DeleteSession": {
			"CREATE TRIGGER slow AFTER DELETE ON sessions",
			func(ctx context.Context, s *sqlite.Store) error {
				_, err := s.DeleteSession(ctx, tokenHash("a"))
				return err
			},
			"SELECT count(*) = 0 FROM sessions",
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := openTemp(t)
			if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
			if err := s.StartSession(t.Context(), newSession("a", now), nil, persistence.Expired{}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Write.ExecContext(t.Context(), c.trigger+slowTrigger); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			go func() {
				for db.Write.Stats().InUse == 0 && t.Context().Err() == nil {
					time.Sleep(100 * time.Microsecond)
				}
				time.Sleep(2 * time.Millisecond) // the statement runs
				cancel()
			}()
			err := c.write(ctx, s)
			if ctx.Err() == nil {
				t.Fatal("the write ended before its context: the trigger isn't slow enough to test anything")
			}
			var stored int
			if qerr := db.Read.QueryRowContext(t.Context(), c.stored).Scan(&stored); qerr != nil {
				t.Fatal(qerr)
			}
			if err != nil || stored != 1 {
				t.Fatalf("the write = %v, stored = %d; want it finished", err, stored)
			}
		})
	}
}
