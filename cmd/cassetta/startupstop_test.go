package main

import (
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

// SIGTERM while serve is still starting (here: its first write waits for a lock another process holds) is a clean stop:
// exit 0 and no error line, as after the start.
func TestServeStoppedDuringStartupExitsZero(t *testing.T) {
	setServeEnv(t)
	dir := checkDir(t, "DELETE FROM settings WHERE key = 'guest_heatmap'") // there is something to seed
	t.Setenv("CASSETTA_DATA_DIR", dir)
	other, err := sqlite.Open(t.Context(), filepath.Join(dir, dbFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	tx, err := other.Write.BeginTx(t.Context(), nil) // BEGIN IMMEDIATE: holds the write lock
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	// A signal that comes before serve listens for it must not end the test binary.
	caught := make(chan os.Signal, 16)
	signal.Notify(caught, syscall.SIGTERM)
	defer signal.Stop(caught)

	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()
	stacks := make([]byte, 1<<20)
	waitUntil(t, "serve waits for the lock", func() bool { // in the driver's busy handler, where only its write can be
		return strings.Contains(string(stacks[:runtime.Stack(stacks, true)]), "modernc.org/sqlite.busyHandler(")
	})
	deadline := time.After(10 * time.Second)
	for {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		select {
		case c := <-code:
			if c != 0 || strings.Contains(stderr.String(), `"level":"ERROR"`) {
				t.Fatalf("exit code = %d, want 0 and no error; stderr:\n%s", c, stderr.String())
			}
			waitForLog(t, &stderr, "stopped")
			return
		case <-time.After(100 * time.Millisecond):
		case <-deadline:
			t.Fatalf("serve did not stop; stderr:\n%s", stderr.String())
		}
	}
}
