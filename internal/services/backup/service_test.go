package backup_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/backup"
)

func asAdmin(t testing.TB) context.Context { return access.WithRole(t.Context(), access.Admin) }

// TestDownloadIsAdminOnly: the service checks the role again (ADR-0015).
func TestDownloadIsAdminOnly(t *testing.T) {
	store, _ := testStore(t)
	svc := backup.NewService(store, backup.Options{})
	if err := svc.Download(t.Context(), io.Discard); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest's download: %v, want ErrUnauthorized", err)
	}
	if err := svc.CanDownload(t.Context()); !errors.Is(err, errs.ErrUnauthorized) {
		t.Errorf("a guest's check: %v, want ErrUnauthorized", err)
	}
}

// TestOneDownloadAtATime: each holds a snapshot open (ADR-0019). The next one may start when it ended, however it ended.
func TestOneDownloadAtATime(t *testing.T) {
	store, db := testStore(t)
	sqlExec(t, db, fillCatalog)
	var log bytes.Buffer
	svc := backup.NewService(store, backup.Options{Logger: slog.New(slog.NewTextHandler(&log, nil))})
	broken := errors.New("broken pipe")
	first := writerFunc(func([]byte) (int, error) {
		if err := svc.Download(asAdmin(t), io.Discard); !errors.Is(err, errs.ErrConflict) {
			t.Errorf("a second download: %v, want ErrConflict", err)
		}
		if err := svc.CanDownload(asAdmin(t)); !errors.Is(err, errs.ErrConflict) {
			t.Errorf("a check meanwhile: %v, want ErrConflict", err)
		}
		return 0, broken
	})
	if err := svc.Download(asAdmin(t), first); !errors.Is(err, broken) {
		t.Fatalf("the first: %v", err)
	}
	if strings.Contains(log.String(), "backup downloaded") {
		t.Errorf("a broken download was logged as one: %s", &log)
	}
	if err := svc.CanDownload(asAdmin(t)); err != nil {
		t.Errorf("a check afterwards: %v", err)
	}
	var buf bytes.Buffer
	if err := svc.Download(asAdmin(t), &buf); err != nil {
		t.Fatalf("a download afterwards: %v", err)
	}
	if files := contents(t, buf.Bytes()); !strings.Contains(files["accounts.ndjson"], "rob") {
		t.Errorf("accounts %q", files["accounts.ndjson"])
	}
	if !strings.Contains(log.String(), "backup downloaded") || strings.Contains(log.String(), "rob") {
		t.Errorf("want one line without the account's name: %s", &log)
	}
}
