package backup_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/backup"
)

// stops is a fresh database that calls close in one of a restore's phases.
type stops struct {
	persistence.FreshDatabase
	phase string
	close func()
}

func (s stops) Write(ctx context.Context, fn func(persistence.Tx) error) error {
	if s.phase == "filling" {
		s.close()
	}
	return s.FreshDatabase.Write(ctx, fn)
}

func (s stops) Check(ctx context.Context, fn func(persistence.CheckTx) error) error {
	if s.phase == "checking" {
		s.close()
	}
	return s.FreshDatabase.Check(ctx, fn)
}

// TestCloseInterruptsARestore: a shutdown in any phase before the swap has committed leaves the old data and no file; one after it changes
// nothing about the outcome.
func TestCloseInterruptsARestore(t *testing.T) {
	for _, phase := range []string{"filling", "checking", "swapping", "swapped"} {
		t.Run(phase, func(t *testing.T) {
			var f restoreFixture
			closed := make(chan struct{})
			shutDown := func() {
				select {
				case <-closed:
					return
				default:
				}
				go func() { f.Close(); close(closed) }()
				for !errors.Is(startErr(t, f), errs.ErrUnavailable) { // Close has begun
					time.Sleep(time.Millisecond)
				}
			}
			f = newRestore(t, "ROB", func(_ *backup.RestoreOptions, s *backup.LiveStore) {
				live := *s
				*s = tampered{
					LiveStore: live, fresh: func(db persistence.FreshDatabase) persistence.FreshDatabase { return stops{db, phase, shutDown} },
					replace: func(ctx context.Context, from persistence.FreshDatabase, opts persistence.ReplaceOptions) error {
						if phase == "swapping" {
							shutDown()
						}
						err := live.Replace(ctx, from.(stops).FreshDatabase, opts)
						if phase == "swapped" {
							shutDown()
						}
						return err
					},
				}
			})
			if _, err := f.Start(asAdmin(t), bytes.NewReader(robs(t)), confirmed); err != nil {
				t.Fatal(err)
			}
			<-closed
			v := f.done(t)
			if phase == "swapped" {
				if v.Status != backup.StatusOK || f.user(t) != "rob" {
					t.Errorf("%+v", v)
				}
				return
			}
			if v.Status != backup.StatusFailed || v.Error != backup.ClassInterrupted || f.user(t) != "ROB" || !f.idle() {
				t.Errorf("%+v of %s", v, f.user(t))
			}
			if names := f.left(t); len(names) != 0 {
				t.Errorf("left %q", names)
			}
			if log := f.log.String(); strings.Contains(log, `"level":"ERROR"`) || strings.Contains(log, `"level":"WARN"`) {
				t.Errorf("a shutdown is no failure:\n%s", log)
			}
		})
	}
}

// startErr is what one more restore is told; its body is no backup.
func startErr(t *testing.T, f restoreFixture) error {
	t.Helper()
	_, err := f.Start(asAdmin(t), strings.NewReader(""), confirmed)
	return err
}

// TestCloseEndsARestoresUpload: an upload that is still received, or waits for the job lock, doesn't hold the shutdown up.
func TestCloseEndsARestoresUpload(t *testing.T) {
	f := newRestore(t, "rob", func(o *backup.RestoreOptions, _ *backup.LiveStore) { o.LockWait = time.Hour })
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()
	read := make(chan struct{})
	body := io.MultiReader(bytes.NewReader(robs(t)), readerFunc(func([]byte) (int, error) { close(read); return 0, io.EOF }))
	done := make(chan error, 1)
	go func() {
		_, err := f.Start(asAdmin(t), body, confirmed)
		done <- err
	}()
	<-read
	f.Close()
	if err := <-done; !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("%v, want ErrUnavailable", err)
	}
	if names := f.left(t); len(names) != 0 {
		t.Errorf("left %q", names)
	}
}

// TestCleanUpAfterAKill: the next start deletes what a killed restore left, and nothing else.
func TestCleanUpAfterAKill(t *testing.T) {
	f := newRestore(t, "rob")
	tmp := filepath.Join(f.dir, "tmp")
	if err := f.CleanUp(t.Context()); err != nil {
		t.Fatalf("without a temp folder: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "restore-folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{
		"tmp/restore-1.zip", "tmp/restore-2.db", "tmp/restore-2.db-wal", "tmp/restore-2.db-shm", "before-restore.db.tmp", "before-restore.db.tmp-journal",
		"tmp/import-1.zip", "tmp/notes.txt", "before-restore.db",
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	release, err := f.lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.CleanUp(t.Context()); err != nil || len(f.left(t)) != len(names)+1 {
		t.Errorf("while another process runs a job: %v, left %q", err, f.left(t))
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := f.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, path := range f.left(t) {
		left = append(left, filepath.Base(path))
	}
	if want := []string{"import-1.zip", "notes.txt", "restore-folder", "before-restore.db"}; !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
	if f.user(t) != "rob" {
		t.Error("the live database changed")
	}
	// The kill may have come after the swap: the log can't say that nothing was replaced.
	if log := f.log.String(); !strings.Contains(log, "files of an interrupted restore") || strings.Contains(log, "as it was") {
		t.Errorf("the log: %s", log)
	}
}

// TestCleanUpKeepsTheNewestSafetyCopy: a complete copy whose restore was killed is of a database that may have been replaced.
func TestCleanUpKeepsTheNewestSafetyCopy(t *testing.T) {
	f := newRestore(t, "rob")
	path := filepath.Join(f.dir, "before-restore.db")
	for name, data := range map[string]string{path: "older", path + ".new": "newer"} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.CleanUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "newer" || len(f.left(t)) != 1 { //nolint:gosec // the test's own path
		t.Errorf("the copy: %q, %v; left %q", b, err, f.left(t))
	}
}
