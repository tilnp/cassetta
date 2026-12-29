package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// setPasswordWait is how long set-password tries to get the job lock, and then the database's writer. Tests lower it.
var setPasswordWait = 30 * time.Second

// lockRetry is the pause between two tries for the job lock.
const lockRetry = 100 * time.Millisecond

// setPassword stores a new admin password (ADR-0015), whatever is stored, a damaged hash too: exit 0 when it did, 1 when it couldn't,
// 2 on a usage error. It counts at once, also on a running server, which reads the hash at every sign-in, and every session ends. It never
// creates or migrates a database.
//
// It holds the job lock while it stores the password: a restore carries the live password into the database that replaces everything, and
// one stored by another process in between would be lost.
func setPassword(args []string, in passwordInput, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "set-password takes no arguments: it reads the password from standard input\n\n%s", usage)
		return 2
	}
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	if err := storePassword(cfg.DataDir, in, stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta set-password: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "ok: the new password counts from now on, and everybody is signed out"); err != nil {
		return 1
	}
	return 0
}

func storePassword(dataDir string, in passwordInput, stderr io.Writer) error {
	db, err := openCurrent(context.Background(), dataDir, sqlite.Open) // before the password is asked for
	if errors.Is(err, errNoDatabase) {
		return fmt.Errorf("%w: start Cassetta once, then try again", err)
	}
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	pw, err := askPassword(in, stderr)
	if err != nil {
		return err
	}
	h, err := password.New(pw)
	if err != nil {
		return err
	}
	// Only now: before it, Ctrl-C must end the command while it reads the password.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	release, err := waitForJobLock(ctx, joblock.New(dataDir))
	if err != nil {
		return err
	}
	defer func() { _ = release() }()
	if err := makePrivate(false, filepath.Join(dataDir, dbFile)); err != nil { // before the hash is in it
		_, _ = fmt.Fprintf(stderr, "cassetta set-password: warning: %s: %v\n", notPrivate, err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	begin := time.Now()
	_, err = store.SetPassword(ctx, h)
	for errors.Is(err, errs.ErrUnavailable) && time.Since(begin) < setPasswordWait { // SQLite has waited already
		_, err = store.SetPassword(ctx, h)
	}
	if errors.Is(err, errs.ErrUnavailable) {
		return errors.New("the database is busy: nothing was changed, try again later")
	}
	return err
}

// waitForJobLock takes the job lock, or gives up after setPasswordWait or once ctx is done.
func waitForJobLock(ctx context.Context, lock *joblock.Lock) (release func() error, err error) {
	for begin := time.Now(); ; {
		release, err := lock.TryAcquire()
		if !errors.Is(err, errs.ErrBusy) {
			return release, err
		}
		if time.Since(begin) >= setPasswordWait {
			return nil, errors.New("an import, a sync, a restore or a timezone change is running: nothing was changed, try again when it ends")
		}
		select {
		case <-time.After(lockRetry):
		case <-ctx.Done():
			return nil, fmt.Errorf("stopped: nothing was changed: %w", ctx.Err())
		}
	}
}
