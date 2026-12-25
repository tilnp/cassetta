package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"modernc.org/sqlite"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// replacePages is how many pages a step of Replace copies (4 MiB): it checks for a shutdown between two steps.
const replacePages = 1024

// Replace makes the live database a copy of from, a complete database with the same schema and page size (a restore,
// ADR-0019), after it has written into from what the live database keeps (carryOver). It copies the pages with SQLite's online backup on the writer's connection, in one write transaction of the live database:
// readers keep the snapshot they have and see the new data with their next transaction, no connection is opened again, and
// until the commit an error, a canceled ctx or a crash leaves the live database as it was. Nobody else may write to from
// meanwhile.
func (s *Store) Replace(ctx context.Context, from *DB) error {
	conn, err := s.db.Write.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	defer func() { _ = conn.Close() }() // back to the pool
	if err := carryOver(ctx, sqlcgen.New(conn), from); err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	if err := conn.Raw(func(c any) error { return s.copyFrom(ctx, c, from.path) }); err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	// The write-ahead log holds the whole new database: move it into the file and give its space back. The data is committed whether that works or
	// not, and a reader with an old snapshot can hold it up: SQLite then does it with a later checkpoint.
	_, _ = conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA wal_checkpoint(TRUNCATE)")
	return nil
}

// carryOver writes into from what must not come from a restore. live reads the live database on its writer's connection, which
// Replace holds, so nothing in the process changes it until the swap is done.
//
// db_generation becomes one that neither database had, so no statistic cached for the old data is served for the new
// (ADR-0013); covers computed for from's data stay current (ADR-0022). The sessions are the live ones, and so is the password's
// fingerprint, which says whom they belong to (ADR-0015).
func carryOver(ctx context.Context, live *sqlcgen.Queries, from *DB) error {
	old, err := dbGeneration(ctx, live)
	if err != nil {
		return err
	}
	sessions, err := live.AllSessions(ctx)
	if err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	credential, err := setting(ctx, live, persistence.SettingAdminCredential)
	if err != nil && !errors.Is(err, errs.ErrNotFound) {
		return err
	}
	return NewStore(from, nil).write(ctx, func(t *Tx) error {
		if err := keepSessions(ctx, t, sessions, credential); err != nil {
			return err
		}
		g, err := dbGeneration(ctx, t.q)
		if err != nil {
			return err
		}
		current := strconv.FormatInt(g, 10)
		next := json.RawMessage(strconv.FormatInt(max(old, g)+1, 10))
		if err := t.SetSetting(ctx, persistence.SettingDBGeneration, next); err != nil {
			return err
		}
		covers, err := setting(ctx, t.q, persistence.SettingCoversGeneration)
		if errors.Is(err, errs.ErrNotFound) || err == nil && string(covers) != current {
			return nil
		}
		if err != nil {
			return err
		}
		return t.SetSetting(ctx, persistence.SettingCoversGeneration, next)
	})
}

// keepSessions makes sessions the only ones in the database t writes to, and credential its admin_credential (nil: none).
func keepSessions(ctx context.Context, t *Tx, sessions []sqlcgen.Session, credential json.RawMessage) error {
	if _, err := t.q.DeleteAllSessions(ctx); err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	for _, se := range sessions {
		if err := t.q.CreateSession(ctx, sqlcgen.CreateSessionParams(se)); err != nil {
			return fmt.Errorf("sessions: %w", err)
		}
	}
	if credential != nil {
		return t.SetSetting(ctx, persistence.SettingAdminCredential, credential)
	}
	if err := t.q.DeleteSetting(ctx, persistence.SettingAdminCredential); err != nil {
		return fmt.Errorf("admin_credential: %w", err)
	}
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
