package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
)

// OpenReadOnly opens an existing database, whose server may be running, only to read it: nothing can be written through it, and
// the file isn't changed. SQLite may leave its two side files (-wal, -shm) beside a database no server has open. Both pools are
// the same one.
//
// SQLite takes the read-only mode only in a "file:" URI. url.URL escapes what a URI gives a meaning ("%", "?", "#").
func OpenReadOnly(ctx context.Context, path string) (*DB, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("sqlite: the database path must be absolute")
	}
	if err := registerFunctions(); err != nil {
		return nil, fmt.Errorf("sqlite: register functions: %w", err)
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=busy_timeout(" + strconv.Itoa(BusyTimeoutMS) + ")&_pragma=query_only(1)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("sqlite: open read-only: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite: open read-only: %w", err)
	}
	return &DB{Write: db, Read: db, path: path}, nil
}
