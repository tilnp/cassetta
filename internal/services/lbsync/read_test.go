package lbsync

import (
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Run and Runs read the runs, admin only; Runs lists the current account's, newest first, at most limit.
func TestReadRuns(t *testing.T) {
	f := newFixture(t)
	first := f.sync(t, Request{Mode: persistence.SyncIncremental})
	second := f.sync(t, Request{Mode: persistence.SyncFull})
	runs, err := f.svc.Runs(adminCtx(t), 10)
	if err != nil || len(runs) != 2 || runs[0].ID != second.ID || runs[1].ID != first.ID {
		t.Fatalf("Runs = %+v, %v", runs, err)
	}
	if runs, err := f.svc.Runs(adminCtx(t), 1); err != nil || len(runs) != 1 || runs[0].ID != second.ID {
		t.Fatalf("Runs(1) = %+v, %v", runs, err)
	}
	if run, err := f.svc.Run(adminCtx(t), first.ID); err != nil || run.ID != first.ID || run.Mode != persistence.SyncIncremental {
		t.Fatalf("Run = %+v, %v", run, err)
	}
	if _, err := f.svc.Run(adminCtx(t), 999); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an unknown run: %v", err)
	}
	if _, err := f.svc.Run(t.Context(), first.ID); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest's Run: %v", err)
	}
	if _, err := f.svc.Runs(t.Context(), 10); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest's Runs: %v", err)
	}
}

// Before setup there are no runs to list.
func TestReadRunsBeforeSetup(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Write.ExecContext(t.Context(), "UPDATE accounts SET is_current = 0"); err != nil {
		t.Fatal(err)
	}
	if runs, err := f.svc.Runs(adminCtx(t), 10); err != nil || len(runs) != 0 {
		t.Fatalf("Runs = %+v, %v", runs, err)
	}
}
