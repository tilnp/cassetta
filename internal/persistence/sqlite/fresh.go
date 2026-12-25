package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/tilnp/cassetta/internal/persistence"
)

// FreshPattern names a fresh database's file; what SQLite keeps beside it has the name and a suffix.
const FreshPattern = "restore-*.db"

// Fresh is a database a restore fills (persistence.FreshDatabase).
type Fresh struct {
	*Store
	db *DB
}

// FreshDatabase makes an empty database with the binary's schema in dir, readable by its owner only. A full disk is
// errs.ErrNotEnoughSpace, here and in what NameFullDisk is given.
func (s *Store) FreshDatabase(ctx context.Context, dir string) (_ persistence.FreshDatabase, err error) {
	f, err := os.CreateTemp(dir, FreshPattern)
	if err != nil {
		return nil, noSpace(fmt.Errorf("sqlite: fresh database: %w", err))
	}
	path := f.Name()
	defer func() {
		if err != nil {
			err = errors.Join(noSpace(err), removeDatabase(path))
		}
	}()
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("sqlite: fresh database: %w", err)
	}
	db, err := Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := Migrate(ctx, db, s.migrations); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Fresh{Store: NewStore(db, s.migrations), db: db}, nil
}

// NameFullDisk adds errs.ErrNotEnoughSpace to an error that says the disk is full. A read can find it so too: SQLite sorts in a file.
func (f *Fresh) NameFullDisk(err error) error { return noSpace(err) }

// Discard closes and deletes the database.
func (f *Fresh) Discard() error {
	if err := errors.Join(f.db.Close(), removeDatabase(f.db.path)); err != nil {
		return fmt.Errorf("sqlite: discard the fresh database: %w", err)
	}
	return nil
}
