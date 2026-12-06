package sqlite

import (
	"context"
	"io/fs"
	"sync"

	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Store implements the persistence interfaces.
type Store struct {
	db         *DB
	migrations fs.FS
	read       *sqlcgen.Queries // unprepared, on the read pool

	mu       sync.Mutex
	prepared *sqlcgen.Queries // on the writer connection, prepared on first use

	bulkExec func(ctx context.Context, query string) error // AfterBulkWrite's statement, on the writer
}

// NewStore returns a Store over db; migrations is the binary's migration set (EmbeddedMigrations in production).
func NewStore(db *DB, migrations fs.FS) *Store {
	s := &Store{db: db, migrations: migrations, read: sqlcgen.New(db.Read)}
	s.bulkExec = func(ctx context.Context, query string) error {
		_, err := s.db.Write.ExecContext(ctx, query)
		return err
	}
	return s
}

// writer returns the queries prepared on the writer connection. They are prepared on first use, not in NewStore,
// because preparing needs the migrated schema; a failed attempt is retried by the next call.
func (s *Store) writer(ctx context.Context) (*sqlcgen.Queries, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prepared == nil {
		q, err := sqlcgen.Prepare(ctx, s.db.Write)
		if err != nil {
			return nil, err
		}
		s.prepared = q
	}
	return s.prepared, nil
}

// Ping runs a trivial query on the read pool.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.db.Read.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// MigrationsCurrent reports whether the applied migration version equals the binary's.
func (s *Store) MigrationsCurrent(ctx context.Context) (bool, error) {
	st, err := Migrations(ctx, s.db.Read, s.migrations)
	if err != nil {
		return false, err
	}
	return st.Status() == MigrationsCurrent, nil
}
