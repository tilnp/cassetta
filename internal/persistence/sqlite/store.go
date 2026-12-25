package sqlite

import (
	"context"
	"io/fs"

	"github.com/tilnp/cassetta/internal/diskspace"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// Store implements the persistence interfaces.
type Store struct {
	db         *DB
	migrations fs.FS
	read       *sqlcgen.Queries // on the read pool
	writeQ     *sqlcgen.Queries // on the writer, outside a transaction (single statements)

	writeError func(error) error // names the error of a failed write further; none in production but a fresh database's

	bulkExec  func(ctx context.Context, query string) error // AfterBulkWrite's statement (maintain in production)
	afterRank func(ctx context.Context)                     // tests only: runs in TopTracks after its rank query
	freeSpace func(dir string) (int64, error)               // diskspace.Free in production
	afterCopy func(what string, remaining int)              // tests only: runs after every step of Replace's copies
}

// NewStore returns a Store over db; migrations is the binary's migration set (EmbeddedMigrations in production).
func NewStore(db *DB, migrations fs.FS) *Store {
	s := &Store{db: db, migrations: migrations, read: sqlcgen.New(db.Read), writeQ: sqlcgen.New(db.Write)}
	s.bulkExec = s.maintain
	s.freeSpace = diskspace.Free
	s.writeError = func(err error) error { return err }
	return s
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
