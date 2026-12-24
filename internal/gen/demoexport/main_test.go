package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbexport"
)

// TestRun: the file is an export of the user that the import reads, every listen of it is valid, and the last one is
// from yesterday.
func TestRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.zip")
	now := time.Date(2026, 5, 4, 13, 0, 0, 0, time.UTC)
	if err := run(path, "demo", now); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path) //nolint:gosec // in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	a, err := lbexport.Open(f, info.Size(), lbexport.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if u, err := a.Username(); err != nil || u != "demo" {
		t.Errorf("Username = %q, %v; want demo", u, err)
	}
	n, last := 0, int64(0)
	if err := a.Walk(t.Context(), func(line []byte) error {
		l, err := listen.DecodeLB(line)
		if err != nil {
			return err
		}
		ts, reason := listen.Validate(l)
		if reason != listen.Valid {
			t.Fatalf("a rejected listen (%s): %s", reason, line)
		}
		n, last = n+1, ts
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n < 10_000 {
		t.Errorf("%d listens, want a library", n)
	}
	if day := time.Unix(last, 0).UTC().Format(time.DateOnly); day != "2026-05-03" {
		t.Errorf("the last listen is from %s, want 2026-05-03", day)
	}
}

func TestRunFails(t *testing.T) {
	if err := run(filepath.Join(t.TempDir(), "missing", "demo.zip"), "demo", time.Now()); err == nil {
		t.Error("no error for a directory that doesn't exist")
	}
}
