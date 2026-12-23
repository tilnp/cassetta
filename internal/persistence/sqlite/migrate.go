package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"

	"github.com/pressly/goose/v3"
)

//go:embed migrations
var embedded embed.FS

// EmbeddedMigrations returns the migrations compiled into the binary.
func EmbeddedMigrations() fs.FS {
	sub, err := fs.Sub(embedded, "migrations")
	if err != nil {
		panic(err) // the directory is embedded above; it always exists
	}
	return sub
}

// versionTable is goose's bookkeeping table.
const versionTable = "goose_db_version"

// MigrationStatus compares the database's migration version with the binary's.
type MigrationStatus string

// Migration states.
const (
	MigrationsCurrent MigrationStatus = "current"
	MigrationsBehind  MigrationStatus = "behind" // the database needs migrations the binary has
	MigrationsAhead   MigrationStatus = "ahead"  // the database was migrated by a newer binary
)

// MigrationState is the database's applied version and the binary's latest.
type MigrationState struct {
	Current int64
	Want    int64
}

// Status says whether the database matches the binary.
func (s MigrationState) Status() MigrationStatus {
	switch {
	case s.Current < s.Want:
		return MigrationsBehind
	case s.Current > s.Want:
		return MigrationsAhead
	default:
		return MigrationsCurrent
	}
}

// NewerSchemaError is a database that a newer version of Cassetta migrated (ADR-0029). Its text goes to the operator:
// it says what to do and names no path.
type NewerSchemaError struct {
	Database int64 // the database's migration version
	Binary   int64 // the binary's latest
}

func (e *NewerSchemaError) Error() string {
	return fmt.Sprintf("the database's schema version (%d) is newer than the latest this version of Cassetta knows (%d): "+
		"run a version that knows it, or restore a copy of the database made before the upgrade", e.Database, e.Binary)
}

// Migrate applies every pending migration of fsys through the writer. With no migrations it does nothing. A database
// whose version is higher than fsys's latest is a *NewerSchemaError, and nothing is written (ADR-0029).
func Migrate(ctx context.Context, db *DB, fsys fs.FS) error {
	st, err := Migrations(ctx, db.Read, fsys)
	if err != nil {
		return err
	}
	if st.Status() == MigrationsAhead {
		return &NewerSchemaError{Database: st.Current, Binary: st.Want}
	}
	if st.Want == 0 {
		return db.Write.PingContext(ctx)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db.Write, fsys)
	if err != nil {
		return fmt.Errorf("sqlite: migrations: %w", err)
	}
	// p.Close would close db.Write, which the caller owns: don't.
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("sqlite: migrate up: %w", err)
	}
	return nil
}

// Migrations reads the applied version with a read-only query (goose's own lookup would create its table) and
// compares it with the latest version in fsys.
func Migrations(ctx context.Context, read *sql.DB, fsys fs.FS) (MigrationState, error) {
	want, err := latestVersion(fsys)
	if err != nil {
		return MigrationState{}, err
	}
	var exists int
	err = read.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = ?", versionTable).Scan(&exists)
	if err != nil {
		return MigrationState{}, fmt.Errorf("sqlite: migration version: %w", err)
	}
	var current sql.NullInt64
	if exists > 0 {
		err = read.QueryRowContext(ctx, "SELECT max(version_id) FROM "+versionTable+" WHERE is_applied").Scan(&current)
		if err != nil {
			return MigrationState{}, fmt.Errorf("sqlite: migration version: %w", err)
		}
	}
	return MigrationState{Current: current.Int64, Want: want}, nil
}

// latestVersion is the highest version among fsys's *.sql files; 0 when there are none.
func latestVersion(fsys fs.FS) (int64, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return 0, fmt.Errorf("sqlite: list migrations: %w", err)
	}
	var latest int64
	for _, name := range names {
		v, err := goose.NumericComponent(path.Base(name))
		if err != nil {
			return 0, fmt.Errorf("sqlite: migration %s: %w", name, err)
		}
		latest = max(latest, v)
	}
	return latest, nil
}
