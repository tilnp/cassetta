package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/tilnp/cassetta/internal/config"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/check"
)

// maxIDs is how many ids of one invariant check prints.
const maxIDs = 20

// checkCmd verifies the database's invariants (docs/schema.md): exit 0 when none is broken, 1 when one is or the
// check couldn't run, 2 on a usage error. It only reads: it never creates or migrates a database. The report names
// invariants and row ids, never a stored value.
func checkCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "check takes no arguments\n\n%s", usage)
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
		_, _ = fmt.Fprintf(stderr, "cassetta check: %v\n", err)
		return 1
	}
	defer func() { _ = db.Close() }()
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	violations, err := check.Run(ctx, store)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta check: %v\n", err)
		return 1
	}
	if len(violations) == 0 {
		if _, err := fmt.Fprintln(stdout, "ok: every invariant holds"); err != nil {
			return 1
		}
		return 0
	}
	for _, v := range violations {
		if _, err := fmt.Fprintln(stdout, report(v)); err != nil {
			return 1
		}
	}
	return 1
}

// errNoDatabase is an empty data directory, or another one than the server's.
var errNoDatabase = errors.New("no database in the data directory")

// openCurrent opens the database with open for a command that works on an existing one: it never creates or migrates it.
func openCurrent(ctx context.Context, dataDir string, open func(context.Context, string) (*sqlite.DB, error)) (*sqlite.DB, error) {
	path := filepath.Join(dataDir, dbFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, errNoDatabase
	} else if err != nil {
		return nil, err
	}
	db, err := open(ctx, path)
	if err != nil {
		return nil, err
	}
	migrations, err := sqlite.Migrations(ctx, db.Read, sqlite.EmbeddedMigrations())
	if err == nil {
		switch migrations.Status() {
		case sqlite.MigrationsBehind:
			err = errors.New("the database lacks this version's migrations: " +
				"start `cassetta serve` of this version once to migrate it")
		case sqlite.MigrationsAhead:
			err = errors.New("a newer version of cassetta migrated the database: use that version")
		case sqlite.MigrationsCurrent:
			return db, nil
		}
	}
	_ = db.Close()
	return nil, err
}

// repairs says how to repair a broken setting.
var repairs = map[string]string{
	"timezone_setting": " (set an IANA zone in the timezone setting: the server is not ready until then)",
	"timezone_rules":   " (start `cassetta serve` of this version once: it rebuilds local_ts with its zone rules)",
}

// report is one line: "orphan_artist: 25 rows: 1, 2, … and 5 more".
func report(v check.Violation) string {
	if len(v.IDs) == 0 {
		return v.Invariant + ": broken" + repairs[v.Invariant]
	}
	ids := make([]string, 0, min(len(v.IDs), maxIDs))
	for _, id := range v.IDs[:min(len(v.IDs), maxIDs)] {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	rows := "rows"
	if len(v.IDs) == 1 {
		rows = "row"
	}
	line := fmt.Sprintf("%s: %d %s: %s", v.Invariant, len(v.IDs), rows, strings.Join(ids, ", "))
	if more := len(v.IDs) - maxIDs; more > 0 {
		line += fmt.Sprintf(" and %d more", more)
	}
	return line
}
