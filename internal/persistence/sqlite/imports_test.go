package sqlite_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

var _ persistence.ImportStore = (*sqlite.Store)(nil)

func TestImportJobLifecycle(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, err := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	created := time.Unix(1_700_000_000, 0)
	id, err := s.CreateImportJob(ctx, a.ID, 14_214_085, created)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ImportJob(ctx, id)
	want := persistence.ImportJob{ID: id, AccountID: a.ID, Status: persistence.ImportRunning, Bytes: 14_214_085, CreatedAt: created}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ImportJob = %+v, %v; want %+v", got, err, want)
	}

	if err := s.SetImportTotal(ctx, id, 65_848); err != nil {
		t.Fatal(err)
	}
	progress := persistence.ImportProgress{Listens: 1000, Inserted: 990, Rejected: map[listen.Reason]int64{listen.ReasonMalformed: 2}}
	if err := s.UpdateImportProgress(ctx, id, progress); err != nil {
		t.Fatal(err)
	}
	want.Total, want.Counted, want.ImportProgress = 65_848, true, progress
	if got, err := s.ImportJob(ctx, id); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("running: %+v, %v; want %+v", got, err, want)
	}

	finished := created.Add(time.Minute)
	final := persistence.ImportProgress{Listens: 65_848, Inserted: 65_840, Rejected: map[listen.Reason]int64{
		listen.ReasonMalformed: 2, listen.ReasonFractional: 1,
	}}
	if err := s.FinishImportJob(ctx, id, persistence.ImportOK, "", final, finished); err != nil {
		t.Fatal(err)
	}
	want.Status, want.ImportProgress, want.FinishedAt = persistence.ImportOK, final, finished
	if got, err := s.ImportJob(ctx, id); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("finished: %+v, %v; want %+v", got, err, want)
	}
	if err := s.FinishImportJob(ctx, id, persistence.ImportFailed, "internal", final, finished); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("finishing a finished import: %v, want ErrNotFound", err)
	}
	if err := s.UpdateImportProgress(ctx, id, persistence.ImportProgress{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ImportJob(ctx, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("progress changed a finished import: %+v", got)
	}
	if _, err := s.ImportJob(ctx, id+1); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("an unknown id: %v, want ErrNotFound", err)
	}
}

func TestFailedImportKeepsItsErrorClass(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	id, err := s.CreateImportJob(ctx, a.ID, 10, time.Unix(5, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.FinishImportJob(ctx, id, persistence.ImportFailed, "too_large", persistence.ImportProgress{}, time.Unix(6, 0)); err != nil {
		t.Fatal(err)
	}
	got, err := s.ImportJob(ctx, id)
	if err != nil || got.Status != persistence.ImportFailed || got.Error != "too_large" || got.Counted || got.Rejected != nil {
		t.Fatalf("ImportJob = %+v, %v", got, err)
	}
}

func TestFailInterruptedImports(t *testing.T) {
	ctx := t.Context()
	s := migratedStore(t)
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	running, _ := s.CreateImportJob(ctx, a.ID, 1, time.Unix(5, 0))
	done, _ := s.CreateImportJob(ctx, a.ID, 1, time.Unix(5, 0))
	if err := s.FinishImportJob(ctx, done, persistence.ImportOK, "", persistence.ImportProgress{}, time.Unix(6, 0)); err != nil {
		t.Fatal(err)
	}
	n, err := s.FailInterruptedImports(ctx, "interrupted", time.Unix(9, 0))
	if err != nil || n != 1 {
		t.Fatalf("FailInterruptedImports = %d, %v; want 1", n, err)
	}
	if got, _ := s.ImportJob(ctx, running); got.Status != persistence.ImportFailed || got.Error != "interrupted" || !got.FinishedAt.Equal(time.Unix(9, 0)) {
		t.Fatalf("the interrupted import: %+v", got)
	}
	if got, _ := s.ImportJob(ctx, done); got.Status != persistence.ImportOK || got.Error != "" {
		t.Fatalf("the finished import: %+v", got)
	}
}

func TestImportJobRefusesACorruptReport(t *testing.T) {
	ctx := t.Context()
	db := migrated(t)
	s := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	a, _ := s.CreateAccount(ctx, "rob", true, time.Unix(1, 0))
	id, _ := s.CreateImportJob(ctx, a.ID, 1, time.Unix(5, 0))
	if _, err := db.Write.ExecContext(ctx, `UPDATE import_jobs SET rejected = '{"s3cr3t": "x"}' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	_, err := s.ImportJob(ctx, id)
	if err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Fatalf("err = %v, want an error that quotes nothing", err)
	}
}
