package sqlite

import (
	"context"
	"io/fs"
)

// Store implements the persistence interfaces.
type Store struct {
	db         *DB
	migrations fs.FS
}

// NewStore returns a Store over db; migrations is the binary's migration set (EmbeddedMigrations in production).
func NewStore(db *DB, migrations fs.FS) *Store { return &Store{db: db, migrations: migrations} }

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
