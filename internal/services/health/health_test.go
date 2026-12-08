package health_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/health"
)

type fakeStore struct {
	pingErr     error
	current     bool
	migErr      error
	block       bool
	sawDeadline bool
	last        *persistence.SyncRun // nil: no finished sync
	lastErr     error
}

func (f *fakeStore) Ping(ctx context.Context) error {
	_, f.sawDeadline = ctx.Deadline()
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.pingErr
}

func (f *fakeStore) MigrationsCurrent(context.Context) (bool, error) { return f.current, f.migErr }

func (f *fakeStore) LastSync(context.Context) (persistence.SyncRun, bool, error) {
	if f.last == nil {
		return persistence.SyncRun{}, false, f.lastErr
	}
	return *f.last, true, f.lastErr
}

func TestReady(t *testing.T) {
	cases := []struct {
		name  string
		store *fakeStore
		ready bool
	}{
		{"ok", &fakeStore{current: true}, true},
		{"db down", &fakeStore{pingErr: errors.New("database is closed"), current: true}, false},
		{"migrations behind", &fakeStore{current: false}, false},
		{"migration check fails", &fakeStore{migErr: errors.New("no such table"), current: true}, false},
		{"db hangs", &fakeStore{block: true, current: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			s := health.NewService(tc.store, slog.New(slog.NewJSONHandler(&buf, nil)))
			s.Timeout = 50 * time.Millisecond
			rep := s.Ready(t.Context())
			if rep.Ready != tc.ready {
				t.Fatalf("Ready = %v, want %v", rep.Ready, tc.ready)
			}
			if rep.LastSync != nil {
				t.Fatalf("LastSync = %+v, want nil before the first sync", rep.LastSync)
			}
			if !tc.store.sawDeadline {
				t.Fatal("the store call had no deadline")
			}
			if !tc.ready && !strings.Contains(buf.String(), `"msg":"not ready"`) {
				t.Fatalf("the reason was not logged: %s", buf.String())
			}
		})
	}
}

// TestHold: while a startup job holds readiness (the timezone rules rebuild, ADR-0014), /readyz is 503 and the
// reason is logged; releasing twice can't release another hold.
func TestHold(t *testing.T) {
	var buf bytes.Buffer
	s := health.NewService(&fakeStore{current: true}, slog.New(slog.NewJSONHandler(&buf, nil)))
	first, second := s.Hold(), s.Hold()
	if s.Ready(t.Context()).Ready {
		t.Fatal("ready while held")
	}
	if !strings.Contains(buf.String(), `"msg":"not ready"`) || !strings.Contains(buf.String(), "startup") {
		t.Fatalf("the reason was not logged: %s", buf.String())
	}
	first()
	first()
	if s.Ready(t.Context()).Ready {
		t.Fatal("ready while the second hold is open")
	}
	second()
	if !s.Ready(t.Context()).Ready {
		t.Fatal("not ready after every hold was released")
	}
}

// ADR-0021: lastSync is the latest finished sync that wasn't skipped; a failed one keeps the server ready, since the
// stats work from the local database.
func TestReadyReportsTheLastSync(t *testing.T) {
	finished := time.Unix(1_765_000_000, 0)
	for _, status := range []persistence.SyncStatus{persistence.SyncOK, persistence.SyncFailed} {
		store := &fakeStore{current: true, last: &persistence.SyncRun{Status: status, FinishedAt: finished}}
		rep := health.NewService(store, nil).Ready(t.Context())
		want := health.LastSync{At: finished, OK: status == persistence.SyncOK}
		if !rep.Ready || rep.LastSync == nil || *rep.LastSync != want {
			t.Fatalf("%s: %+v, want ready with %+v", status, rep, want)
		}
	}
}

// A database that can't read the last sync is not ready; the reason is logged.
func TestReadyLastSyncFails(t *testing.T) {
	var buf bytes.Buffer
	store := &fakeStore{current: true, lastErr: errors.New("no such table: sync_runs")}
	rep := health.NewService(store, slog.New(slog.NewJSONHandler(&buf, nil))).Ready(t.Context())
	if rep.Ready || rep.LastSync != nil || !strings.Contains(buf.String(), "sync_runs") {
		t.Fatalf("%+v, log %s", rep, buf.String())
	}
}
