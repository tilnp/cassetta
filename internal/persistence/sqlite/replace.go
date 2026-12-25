package sqlite

import (
	"context"
	"errors"
	"fmt"

	"modernc.org/sqlite"
)

// replacePages is how many pages a step of Replace copies (4 MiB): it checks for a shutdown between two steps.
const replacePages = 1024

// Replace makes the live database a copy of from, a complete database with the same schema and page size (a restore,
// ADR-0019). It copies the pages with SQLite's online backup on the writer's connection, in one write transaction of the live database:
// readers keep the snapshot they have and see the new data with their next transaction, no connection is opened again, and
// until the commit an error, a canceled ctx or a crash leaves the live database as it was. Nobody else may write to from
// meanwhile.
func (s *Store) Replace(ctx context.Context, from *DB) error {
	conn, err := s.db.Write.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	defer func() { _ = conn.Close() }() // back to the pool
	if err := conn.Raw(func(c any) error { return s.copyFrom(ctx, c, from.path) }); err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	// The write-ahead log holds the whole new database: move it into the file and give its space back. The data is committed whether that works or
	// not, and a reader with an old snapshot can hold it up: SQLite then does it with a later checkpoint.
	_, _ = conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA wal_checkpoint(TRUNCATE)")
	return nil
}

// restorer is the driver's connection.
type restorer interface {
	NewRestore(srcURI string) (*sqlite.Backup, error)
}

// copyFrom copies the database file at path over the one c is connected to.
func (s *Store) copyFrom(ctx context.Context, c any, path string) (err error) {
	r, ok := c.(restorer)
	if !ok {
		return errors.New("the driver has no online backup")
	}
	b, err := r.NewRestore(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, b.Finish()) }() // the last step has committed; before it, this rolls back
	for more := true; more; {
		if err := ctx.Err(); err != nil {
			return err
		}
		if more, err = b.Step(replacePages); err != nil {
			return err
		}
		if s.afterCopy != nil {
			s.afterCopy(b.Remaining())
		}
	}
	return nil
}
