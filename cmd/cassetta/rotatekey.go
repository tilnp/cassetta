package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"syscall"
	"time"

	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
)

// rotateWait is how long rotate-art-key tries to get the database's writer: a batch of an import holds it 13 to 17 s
// (ADR-0015). Tests lower it.
var rotateWait = 30 * time.Second

// rotateArtKey replaces the key that signs the covers' addresses (ADR-0022): exit 0 when it did, 1 when it couldn't, 2 on a
// usage error. A running server uses the new key from its next answer on. The key is never printed.
func rotateArtKey(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "rotate-art-key takes no arguments\n\n%s", usage)
		return 2
	}
	cfg, err := config.Load(config.OSSource())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta: invalid configuration:\n%v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	db, err := openCurrent(ctx, cfg.DataDir, sqlite.Open)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta rotate-art-key: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	covers := art.NewService(sqlite.NewStore(db, sqlite.EmbeddedMigrations()), art.Options{})
	defer covers.Close()
	begin := time.Now()
	err = covers.RotateKey(ctx)
	for errors.Is(err, errs.ErrUnavailable) && time.Since(begin) < rotateWait {
		err = covers.RotateKey(ctx)
	}
	switch {
	case errors.Is(err, errs.ErrUnavailable):
		_, _ = fmt.Fprintln(stderr, "cassetta rotate-art-key: the database is busy: the key is unchanged, try again later")
		return 1
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "cassetta rotate-art-key: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "ok: a new key signs the covers' addresses; the old addresses no longer work"); err != nil {
		return 1
	}
	return 0
}
