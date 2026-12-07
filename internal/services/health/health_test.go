package health_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/services/health"
)

type fakeStore struct {
	pingErr     error
	current     bool
	migErr      error
	block       bool
	sawDeadline bool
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
				t.Fatalf("LastSync = %+v, want nil until M6", rep.LastSync)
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
