package sqlite_test

import (
	"sync"
	"testing"
	"time"
)

// TestConcurrentWriteTransactionsAllCommit: the single writer serializes write transactions, so none fails with
// SQLITE_BUSY (ADR-0003).
func TestConcurrentWriteTransactionsAllCommit(t *testing.T) {
	db := openTemp(t)
	if _, err := db.Write.ExecContext(t.Context(), "CREATE TABLE t (n INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if n := db.Write.Stats().MaxOpenConnections; n != 1 {
		t.Fatalf("writer pool allows %d connections, want 1", n)
	}

	const writers = 50
	var wg sync.WaitGroup
	errc := make(chan error, writers)
	for i := range writers {
		wg.Go(func() {
			tx, err := db.Write.BeginTx(t.Context(), nil)
			if err != nil {
				errc <- err
				return
			}
			// Read-then-write inside the transaction, the pattern that upgrades a lock and can hit SQLITE_BUSY.
			var count int
			if err := tx.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&count); err != nil {
				_ = tx.Rollback()
				errc <- err
				return
			}
			time.Sleep(time.Millisecond)
			if _, err := tx.ExecContext(t.Context(), "INSERT INTO t (n) VALUES (?)", i); err != nil {
				_ = tx.Rollback()
				errc <- err
				return
			}
			errc <- tx.Commit()
		})
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Errorf("write transaction failed: %v", err)
		}
	}
	var n int
	if err := db.Read.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != writers {
		t.Fatalf("rows = %d, want %d", n, writers)
	}
}
