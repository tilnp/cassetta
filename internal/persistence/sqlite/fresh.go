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

// FreshDatabase makes an empty database with the binary's schema in dir, readable by its owner only.
func (s *Store) FreshDatabase(ctx context.Context, dir string) (_ persistence.FreshDatabase, err error) {
	f, err := os.CreateTemp(dir, FreshPattern)
	if err != nil {
		return nil, fmt.Errorf("sqlite: fresh database: %w", err)
	}
	path := f.Name()
	defer func() {
		if err != nil {
			err = errors.Join(err, removeDatabase(path))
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

// Write is Store.Write; a full disk is errs.ErrNotEnoughSpace, since filling the database is what takes the room.
func (f *Fresh) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	return noSpace(f.Store.Write(ctx, fn))
}

// AfterBulkWrite is Store.AfterBulkWrite; for a full disk see Write.
func (f *Fresh) AfterBulkWrite(ctx context.Context, kind persistence.BulkKind) error {
	return noSpace(f.Store.AfterBulkWrite(ctx, kind))
}

// Discard closes and deletes the database.
func (f *Fresh) Discard() error {
	if err := errors.Join(f.db.Close(), removeDatabase(f.db.path)); err != nil {
		return fmt.Errorf("sqlite: discard the fresh database: %w", err)
	}
	return nil
}
