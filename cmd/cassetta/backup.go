package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/version"
)

// The command has the download's limits (ADR-0019): the backup's snapshot holds the write-ahead log of a running server back.
// Tests lower them.
var (
	backupIdle  = api.BackupIdleTimeout
	backupTotal = api.BackupTimeout
)

var (
	errBackupStalled = errors.New("whatever reads the output took nothing for too long")
	errBackupTooLong = errors.New("it took too long")
)

// backupCmd writes a backup to standard output (ADR-0019), also while the server runs: exit 0 when it is complete, 1 when it isn't
// or can't be made, 2 on a usage error. It opens the database read-only and refuses one that isn't of exactly this version's
// schema. Only standard error says what went wrong.
func backupCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "backup takes no arguments: it writes the backup to standard output\n\n%s", usage)
		return 2
	}
	fail := func(format string, a ...any) int {
		_, _ = fmt.Fprintf(stderr, "cassetta backup: "+format+"\n", a...)
		return 1
	}
	if f, ok := stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) { //nolint:gosec // a file descriptor fits in an int
		return fail("a backup is a zip file, not for a terminal: send it to a file, as in `cassetta backup > backup.zip`")
	}
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	// Go ends a program whose standard output is a broken pipe, unless it asks for the signal: then the write fails.
	broken := make(chan os.Signal, 1)
	signal.Notify(broken, syscall.SIGPIPE)
	defer signal.Stop(broken)
	ctx, cancel := context.WithTimeoutCause(ctx, backupTotal, errBackupTooLong)
	defer cancel()

	db, err := openCurrent(ctx, cfg.DataDir, sqlite.OpenReadOnly)
	if err != nil {
		return fail("%v", err)
	}
	defer func() { _ = db.Close() }()
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	err = backup.Write(ctx, store, &pacedWriter{ctx: ctx, w: stdout, idle: backupIdle}, backup.WriteOptions{App: version.String()})
	if errors.Is(err, errs.ErrSetupRequired) {
		return fail("no ListenBrainz account is set up yet: there is nothing to back up")
	}
	if err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return fail("%v: what was written is not a complete backup", err)
	}
	return 0
}

// pacedWriter gives up a write that takes longer than idle or outlives ctx, which a blocked pipe never does by itself. The write
// given up goes on until the process ends, so it has its own copy of the bytes and none follows it.
type pacedWriter struct {
	ctx  context.Context
	w    io.Writer
	idle time.Duration
	buf  []byte
	err  error // of the first write that failed
}

func (p *pacedWriter) Write(b []byte) (int, error) {
	if p.err != nil {
		return 0, p.err
	}
	p.buf = append(p.buf[:0], b...)
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := p.w.Write(p.buf)
		done <- result{n, err}
	}()
	timer := time.NewTimer(p.idle)
	defer timer.Stop()
	select {
	case r := <-done:
		p.err = r.err
		return r.n, r.err
	case <-timer.C:
		p.err = errBackupStalled
	case <-p.ctx.Done():
		p.err = context.Cause(p.ctx)
	}
	return 0, p.err
}
