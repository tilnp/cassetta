package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"modernc.org/sqlite"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite/sqlcgen"
)

// replacePages is how many pages a step of Replace copies (4 MiB): it checks for a shutdown between two steps.
const replacePages = 1024

// SpaceReserve is how much room a restore leaves on the disk (64 MiB), so that nothing else Cassetta writes fails meanwhile.
const SpaceReserve = 64 << 20

// Replace makes the live database a copy of fresh, which FreshDatabase made (a restore, ADR-0019), after it has written into it
// what the live database keeps (carryOver). It copies the pages with SQLite's online backup on the writer's connection, in one
// write transaction of the live database: readers keep the snapshot they have and see the new data with their next transaction,
// no connection is opened again, and until the commit an error, a canceled ctx or a crash leaves the live database as it was.
// Nobody else may write to fresh meanwhile.
//
// The database it replaces is kept at opts.SafetyCopy, unless it has no account: nothing was ever stored in it then (ADR-0019). With too little
// free space for what it writes, Replace fails with errs.ErrNotEnoughSpace before it writes to the live database or the copy, and with
// errs.ErrAccountChanged when the live account isn't opts.Account: a setup may have finished meanwhile.
func (s *Store) Replace(ctx context.Context, fresh persistence.FreshDatabase, opts persistence.ReplaceOptions) error {
	f, ok := fresh.(*Fresh)
	if !ok {
		return errors.New("sqlite: replace: not a database of FreshDatabase")
	}
	from := f.db
	conn, err := s.db.Write.Conn(ctx)
	if err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	defer func() { _ = conn.Close() }() // back to the pool
	account, err := currentUsername(ctx, conn)
	if err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	if account != opts.Account {
		return fmt.Errorf("sqlite: replace: %w", errs.ErrAccountChanged)
	}
	if err := placeCopy(opts.SafetyCopy); err != nil { // of a swap that was killed
		return fmt.Errorf("sqlite: replace: the last safety copy: %w", noSpace(err))
	}
	if err := carryOver(ctx, sqlcgen.New(conn), from); err != nil {
		return fmt.Errorf("sqlite: replace: %w", noSpace(err))
	}
	if err := s.enoughSpace(ctx, conn, from); err != nil {
		return fmt.Errorf("sqlite: replace: %w", err)
	}
	if account != "" {
		if err := s.keepOld(ctx, conn, opts.SafetyCopy); err != nil {
			_ = os.Remove(opts.SafetyCopy + persistence.UnplacedSuffix) // nothing was replaced: the previous copy stays
			return fmt.Errorf("sqlite: replace: safety copy: %w", noSpace(err))
		}
	}
	err = s.copyPages(ctx, conn, "swap", func(c backuper) (*sqlite.Backup, error) { return c.NewRestore(from.path) })
	if err != nil {
		_ = os.Remove(opts.SafetyCopy + persistence.UnplacedSuffix) // nothing was replaced: the previous copy stays
	} else {
		_ = placeCopy(opts.SafetyCopy) // else the next restore or start does it: the swap is committed
	}
	// The write-ahead log holds the new database, or the part of it that was copied: move what is committed into the file and give the space
	// back. A reader with an old snapshot can hold that up. Then a later checkpoint moves it, and the file shrinks to maxIdleLog.
	_, _ = conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA wal_checkpoint(TRUNCATE)")
	if err != nil {
		return fmt.Errorf("sqlite: replace: %w", noSpace(err))
	}
	return nil
}

// placeCopy puts a complete safety copy in the place of the previous one, if there is one to put.
func placeCopy(path string) error {
	if err := os.Rename(path+persistence.UnplacedSuffix, path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	return syncPath(filepath.Dir(path))
}

// carryOver writes into from what must not come from a restore. live reads the live database on its writer's connection, which
// Replace holds, so nothing in the process changes it until the swap is done.
//
// db_generation becomes one that neither database had, so no statistic cached for the old data is served for the new
// (ADR-0013); covers computed for from's data stay current (ADR-0022). The sessions are the live ones, and so are the password's hash
// and its fingerprint, which says whom they belong to (ADR-0015): a restore never changes the password.
func carryOver(ctx context.Context, live *sqlcgen.Queries, from *DB) error {
	old, err := dbGeneration(ctx, live)
	if err != nil {
		return err
	}
	sessions, err := live.AllSessions(ctx)
	if err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	credentials := map[string]json.RawMessage{persistence.SettingAdminPasswordHash: nil, persistence.SettingAdminCredential: nil}
	for key := range credentials {
		if credentials[key], err = setting(ctx, live, key); err != nil && !errors.Is(err, errs.ErrNotFound) {
			return err
		}
	}
	return NewStore(from, nil).write(ctx, func(t *Tx) error {
		if err := keepSessions(ctx, t, sessions, credentials); err != nil {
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

// keepSessions makes sessions the only ones in the database t writes to, and credentials the settings of the password they belong to (nil: unset).
func keepSessions(ctx context.Context, t *Tx, sessions []sqlcgen.Session, credentials map[string]json.RawMessage) error {
	if _, err := t.q.DeleteAllSessions(ctx); err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	for _, se := range sessions {
		if err := t.q.CreateSession(ctx, sqlcgen.CreateSessionParams(se)); err != nil {
			return fmt.Errorf("sessions: %w", err)
		}
	}
	for key, value := range credentials {
		if value == nil {
			if err := t.q.DeleteSetting(ctx, key); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			continue
		}
		if err := t.SetSetting(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}

// currentUsername is the username of the current account as q sees it, "" without one.
func currentUsername(ctx context.Context, q sqlcgen.DBTX) (string, error) {
	a, err := sqlcgen.New(q).CurrentAccount(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return a.LbUsername, err
}

// SpaceToReplace is about how much free space it takes to make a fresh database of freshBytes and replace the live one with it.
func (s *Store) SpaceToReplace(ctx context.Context, freshBytes int64) (int64, error) {
	need, err := s.swapSpace(ctx, s.db.Read, freshBytes)
	if err != nil {
		return 0, fmt.Errorf("sqlite: space for a replacement: %w", err)
	}
	return freshBytes + need, nil
}

// swapSpace is how much free space the swap needs for a fresh database of freshBytes: the safety copy, the write-ahead log with
// every page of the fresh database, and what the live file grows by when that log is moved into it.
func (s *Store) swapSpace(ctx context.Context, live interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, freshBytes int64,
) (int64, error) {
	var pages, pageSize int64
	if err := live.QueryRowContext(ctx, "SELECT page_count, page_size FROM pragma_page_count, pragma_page_size").Scan(&pages, &pageSize); err != nil {
		return 0, err
	}
	fi, err := os.Stat(s.db.path)
	if err != nil {
		return 0, err
	}
	const walFrame, walHeader = 24, 32 // bytes besides the page, https://sqlite.org/fileformat2.html#the_write_ahead_log
	return pages*pageSize + freshBytes + freshBytes/pageSize*walFrame + walHeader + max(0, freshBytes-fi.Size()) + SpaceReserve, nil
}

// enoughSpace checks that the disk has room for what the swap writes.
func (s *Store) enoughSpace(ctx context.Context, live *sql.Conn, from *DB) error {
	var fresh int64
	if err := from.Write.QueryRowContext(ctx, "SELECT page_count * page_size FROM pragma_page_count, pragma_page_size").Scan(&fresh); err != nil {
		return err
	}
	need, err := s.swapSpace(ctx, live, fresh)
	if err != nil {
		return err
	}
	free, err := s.freeSpace(filepath.Dir(s.db.path))
	if err != nil {
		return err
	}
	if free < need {
		return fmt.Errorf("%d bytes free of the %d the swap needs: %w", free, need, errs.ErrNotEnoughSpace)
	}
	return nil
}

// keepOld copies the live database, whose writer is conn, to a file beside path, named with persistence.UnplacedSuffix once it is
// complete and on the disk. It takes the place of the previous copy when the swap has committed (placeCopy).
func (s *Store) keepOld(ctx context.Context, conn *sql.Conn, path string) (err error) {
	tmp := path + ".tmp"
	if err := removeDatabase(tmp); err != nil { // of a crash
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeDatabase(tmp))
		}
	}()
	// SQLite would create it readable for others.
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // a fixed name in the data folder
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := s.copyPages(ctx, conn, "safety copy", func(c backuper) (*sqlite.Backup, error) { return c.NewBackup(tmp) }); err != nil {
		return err
	}
	if err := syncPath(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path+persistence.UnplacedSuffix); err != nil {
		return err
	}
	return syncPath(filepath.Dir(path))
}

// syncPath writes a file, or a folder's names, to the disk.
func syncPath(path string) error {
	f, err := os.Open(path) //nolint:gosec // a fixed name in the data folder
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// removeDatabase deletes a database file and what SQLite keeps beside it.
func removeDatabase(path string) error {
	var all error
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			all = errors.Join(all, err)
		}
	}
	return all
}

// backuper is the driver's connection.
type backuper interface {
	NewBackup(dstURI string) (*sqlite.Backup, error)
	NewRestore(srcURI string) (*sqlite.Backup, error)
}

// copyPages copies a whole database with SQLite's online backup, which start begins on conn. what names the copy for the
// tests' hook.
func (s *Store) copyPages(ctx context.Context, conn *sql.Conn, what string, start func(backuper) (*sqlite.Backup, error)) error {
	return conn.Raw(func(c any) (err error) {
		d, ok := c.(backuper)
		if !ok {
			return errors.New("the driver has no online backup")
		}
		b, err := start(d)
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
				s.afterCopy(what, b.Remaining())
			}
		}
		return nil
	})
}
