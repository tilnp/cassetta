package lbsync

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

func adminCtx(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// runCount is how many sync runs are recorded.
func runCount(t *testing.T, f fixture) string {
	t.Helper()
	return sqlStrings(t, f.db, "SELECT COUNT(*) || '' FROM sync_runs")[0]
}

// Start records the run, returns it running, and syncs in the background.
func TestStartRunsInTheBackground(t *testing.T) {
	f := newFixture(t)
	f.onLB(raw(day, "a", "A", "T"))
	run, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental})
	if err != nil || run.ID == 0 || run.Status != persistence.SyncRunning || run.Mode != persistence.SyncIncremental ||
		run.AccountID != f.account.ID || !run.StartedAt.Equal(testNow) {
		t.Fatalf("Start = %+v, %v", run, err)
	}
	f.svc.Wait()
	stored, err := f.store.SyncRun(t.Context(), run.ID)
	if err != nil || stored.Status != persistence.SyncOK || stored.Inserted != 1 {
		t.Fatalf("run %+v, %v", stored, err)
	}
	if release, err := f.lock.TryAcquire(); err != nil { // the job released the lock
		t.Fatalf("the lock is still held: %v", err)
	} else {
		_ = release()
	}
}

// ADR-0015: only the admin starts a sync, and a guest's attempt records nothing.
func TestStartIsAdminOnly(t *testing.T) {
	f := newFixture(t)
	for _, ctx := range []context.Context{t.Context(), access.WithRole(t.Context(), access.Guest)} {
		if _, err := f.svc.Start(ctx, Request{Mode: persistence.SyncFull}); !errors.Is(err, errs.ErrUnauthorized) {
			t.Fatalf("err = %v", err)
		}
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
}

// A request is checked before anything else happens: the mode, and a range's bounds (only a range has them).
func TestStartValidates(t *testing.T) {
	f := newFixture(t)
	from, to := testNow.Add(-2*day), testNow.Add(-day)
	for _, c := range []struct {
		req  Request
		want []errs.FieldError
	}{
		{Request{Mode: "sometimes"}, []errs.FieldError{{Path: "/mode", Rule: "enum"}}},
		{Request{Mode: persistence.SyncRange}, []errs.FieldError{{Path: "/from", Rule: "required"}, {Path: "/to", Rule: "required"}}},
		{Request{Mode: persistence.SyncRange, From: ptr(from)}, []errs.FieldError{{Path: "/to", Rule: "required"}}},
		{Request{Mode: persistence.SyncRange, From: ptr(to), To: ptr(from)}, []errs.FieldError{{Path: "/to", Rule: "afterFrom"}}},
		{Request{Mode: persistence.SyncRange, From: ptr(from), To: ptr(from)}, []errs.FieldError{{Path: "/to", Rule: "afterFrom"}}},
		{Request{Mode: persistence.SyncRange, From: ptr(time.Unix(-1, 0)), To: ptr(to)}, []errs.FieldError{{Path: "/from", Rule: "minimum"}}},
		{Request{Mode: persistence.SyncRange, From: ptr(from), To: ptr(time.Unix(253402214401, 0))}, []errs.FieldError{{Path: "/to", Rule: "maximum"}}},
		{Request{Mode: persistence.SyncFull, From: ptr(from)}, []errs.FieldError{{Path: "/from", Rule: "rangeOnly"}}},
		{Request{Mode: persistence.SyncIncremental, To: ptr(to)}, []errs.FieldError{{Path: "/to", Rule: "rangeOnly"}}},
		{Request{Mode: persistence.SyncFull, From: ptr(time.Time{})}, []errs.FieldError{{Path: "/from", Rule: "rangeOnly"}}}, // the zero instant is given
		{Request{Mode: persistence.SyncRange, From: ptr(time.Time{}), To: ptr(to)}, []errs.FieldError{{Path: "/from", Rule: "minimum"}}},
	} {
		_, err := f.svc.Start(adminCtx(t), c.req)
		var v *errs.ValidationError
		if !errors.As(err, &v) || !slices.Equal(v.Fields, c.want) {
			t.Fatalf("%+v: err = %v, want %v", c.req, err, c.want)
		}
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncRange, From: ptr(from), To: ptr(to)}); err != nil {
		t.Fatalf("a valid range: %v", err)
	}
	f.svc.Wait()
}

// Before setup there is no account to sync: a conflict.
func TestStartWithoutAnAccount(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Write.ExecContext(t.Context(), "UPDATE accounts SET is_current = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncFull}); !errors.Is(err, errs.ErrSetupRequired) {
		t.Fatalf("err = %v", err)
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
}

// ADR-0020: 5 starts, then one per 10 minutes; past it a 429 says how long to wait.
func TestStartRateLimit(t *testing.T) {
	f := newFixture(t)
	for i := range DefaultRateBurst {
		if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental}); err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
		f.svc.Wait()
	}
	_, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental})
	var rl *errs.RateLimitedError
	if !errors.As(err, &rl) || rl.RetryAfter <= 0 || rl.RetryAfter > DefaultRateEvery {
		t.Fatalf("err = %v, want a 429 with Retry-After", err)
	}
	if n := runCount(t, f); n != "5" {
		t.Fatalf("%s runs", n)
	}
}

// While any job holds the lock a start is busy (409), and its rate-limit token is given back: the admin may retry.
func TestStartWhileTheLockIsHeld(t *testing.T) {
	f := newFixture(t)
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	for range DefaultRateBurst + 2 {
		if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncFull}); !errors.Is(err, errs.ErrBusy) {
			t.Fatalf("err = %v, want busy", err)
		}
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
	_ = release()
	for i := range DefaultRateBurst {
		if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncIncremental}); err != nil {
			t.Fatalf("start %d after the busy ones: %v (their tokens were not given back)", i+1, err)
		}
		f.svc.Wait()
	}
}

// After Close every start is refused as unavailable (503), recording nothing.
func TestStartAfterClose(t *testing.T) {
	f := newFixture(t)
	f.svc.Close()
	if _, err := f.svc.Start(adminCtx(t), Request{Mode: persistence.SyncFull}); !errors.Is(err, errs.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if n := runCount(t, f); n != "0" {
		t.Fatalf("%s runs", n)
	}
}
