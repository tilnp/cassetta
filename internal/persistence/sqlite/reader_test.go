package sqlite_test

import (
	"context"
	"testing"
	"time"
)

// TestReadDuringOpenWriteTransaction: with WAL a reader neither waits for nor sees an open write transaction.
func TestReadDuringOpenWriteTransaction(t *testing.T) {
	db := openTemp(t)
	if _, err := db.Write.ExecContext(t.Context(), "CREATE TABLE t (n INTEGER); INSERT INTO t VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "INSERT INTO t VALUES (2)"); err != nil {
		t.Fatal(err)
	}

	// Well under the busy timeout: a reader blocked by the writer would run into it.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var n int
	if err := db.Read.QueryRowContext(ctx, "SELECT count(*) FROM t").Scan(&n); err != nil {
		t.Fatalf("read while a write transaction is open: %v", err)
	}
	if n != 1 {
		t.Fatalf("reader saw %d rows, want 1 (the uncommitted row must be invisible)", n)
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&n); err != nil || n != 2 {
		t.Fatalf("after commit: %d rows, err %v; want 2", n, err)
	}
}
