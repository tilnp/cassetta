// Package sqlite implements the persistence interfaces on SQLite through modernc.org/sqlite (pure Go, ADR-0003).
// Only cmd/… imports it (ADR-0002).
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// BusyTimeoutMS is how long a connection waits for a lock before SQLITE_BUSY.
const BusyTimeoutMS = 5000

// readConns caps the read pool.
const readConns = 8

// DB is the database: one writer connection (ADR-0003: single writer) and a pool of query-only readers (WAL lets
// them read while the writer writes).
type DB struct {
	Write *sql.DB
	Read  *sql.DB

	path string // the database file
}

// pragmas are set by the driver on every new connection, so no pooled connection can miss one.
var pragmas = "_pragma=foreign_keys(1)&_pragma=busy_timeout(" + strconv.Itoa(BusyTimeoutMS) + ")" +
	"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=journal_size_limit(" + strconv.Itoa(maxIdleLog) + ")"

// maxIdleLog is how large the write-ahead log's file may stay once SQLite starts it again from the beginning. Without it the file would keep
// the size of the largest transaction, which for a restore is that of the whole database (ADR-0019).
const maxIdleLog = 64 << 20

// Open opens (creating if needed) the database file at path, an absolute path.
//
// The DSN is the plain path, never a "file:" URI: SQLite percent-decodes a URI, so a '%' in the path would open
// another file. The driver cuts a plain name at the first '?', which is why a path holding one is refused.
func Open(ctx context.Context, path string) (*DB, error) {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "?#") {
		return nil, errors.New("sqlite: the database path must be absolute and contain no '?' or '#'")
	}
	if err := registerFunctions(); err != nil {
		return nil, fmt.Errorf("sqlite: register functions: %w", err)
	}
	// The writer begins transactions with BEGIN IMMEDIATE: it takes the write lock up front instead of failing
	// with SQLITE_BUSY when a deferred transaction later tries to upgrade.
	w, err := sql.Open("sqlite", path+"?"+pragmas+"&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("sqlite: open writer: %w", err)
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)
	w.SetConnMaxIdleTime(0)
	if err := w.PingContext(ctx); err != nil { // creates the file and switches it to WAL before any reader opens
		_ = w.Close()
		return nil, fmt.Errorf("sqlite: ping writer: %w", err)
	}

	r, err := sql.Open("sqlite", path+"?"+pragmas+"&_pragma=query_only(1)")
	if err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("sqlite: open reader: %w", err)
	}
	r.SetMaxOpenConns(readConns)
	r.SetMaxIdleConns(readConns)
	if err := r.PingContext(ctx); err != nil {
		_ = w.Close()
		_ = r.Close()
		return nil, fmt.Errorf("sqlite: ping reader: %w", err)
	}
	return &DB{Write: w, Read: r, path: path}, nil
}

// Close closes both pools.
func (db *DB) Close() error {
	return errors.Join(db.Read.Close(), db.Write.Close())
}
