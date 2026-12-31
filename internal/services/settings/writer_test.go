package settings_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/boundwait"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// A save waits for the database's writer, which a long transaction holds, only up to a limit, and not once the server is
// told to stop: a 503 (ADR-0015). Nothing is stored and the sync scheduler isn't woken.
func TestSavesWaitingForTheWriter(t *testing.T) {
	yes := true
	saves := map[string]func(ctx context.Context, s *settings.Service) error{
		"sync schedule": func(ctx context.Context, s *settings.Service) error {
			_, err := s.SetSyncSchedule(ctx, settings.SyncSchedule{Enabled: false, IntervalHours: 24})
			return err
		},
		"guest access": func(ctx context.Context, s *settings.Service) error {
			_, err := s.SetGuestAccess(ctx, settings.GuestAccessInput{Timeframes: []string{"custom"}, Heatmap: &yes, ShowMore: &yes, Rewind: new(rewind.Access)})
			return err
		},
		"the cards of Rewind": func(ctx context.Context, s *settings.Service) error {
			_, err := s.SetRewindCards(ctx, []string{"duo"})
			return err
		},
		"a new theme": func(ctx context.Context, s *settings.Service) error {
			_, err := s.CreateTheme(ctx, "Sunset", sunset)
			return err
		},
		"the chosen theme": func(ctx context.Context, s *settings.Service) error {
			_, err := s.ChooseTheme(ctx, "moss")
			return err
		},
		"keyboard shortcuts": func(ctx context.Context, s *settings.Service) error {
			_, err := s.SetShortcuts(ctx, false)
			return err
		},
		"cover art": func(ctx context.Context, s *settings.Service) error {
			_, err := s.SetCoverArt(ctx, false)
			return err
		},
	}
	ends := []struct {
		name string
		end  func(hangUp, stop context.CancelFunc)
		want error
		took time.Duration // on the bubble's clock
	}{
		{"the limit", func(_, _ context.CancelFunc) {}, errs.ErrUnavailable, boundwait.WriterLimit},
		{"a shutdown", func(_, stop context.CancelFunc) { stop() }, errs.ErrUnavailable, 0},
		{"the client hangs up", func(hangUp, _ context.CancelFunc) { hangUp() }, context.Canceled, 0},
	}
	for name, save := range saves {
		for _, c := range ends {
			t.Run(name+"/"+c.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store := seededStore(t)
					before, err := settings.NewService(store).Read(admin(t))
					if err != nil {
						t.Fatal(err)
					}
					stopping, stop := context.WithCancel(t.Context())
					defer stop()
					ctx, hangUp := context.WithCancel(admin(t))
					defer hangUp()
					svc := settings.NewService(store)
					svc.StopWith(stopping)
					woken := 0
					svc.OnScheduleChange(func() { woken++ })

					held, free, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
					go func() {
						done <- store.Write(t.Context(), func(persistence.Tx) error { close(held); <-free; return nil })
					}()
					<-held
					saved := make(chan error, 1)
					go func() { saved <- save(ctx, svc) }()
					synctest.Wait()
					select {
					case err := <-saved:
						t.Fatalf("the save returned %v without waiting for the writer", err)
					default:
					}
					start := time.Now()
					c.end(hangUp, stop)
					if err := <-saved; !errors.Is(err, c.want) {
						t.Errorf("got %v, want %v", err, c.want)
					}
					if took := time.Since(start); took != c.took {
						t.Errorf("the wait ended after %v, want %v", took, c.took)
					}
					close(free)
					if err := <-done; err != nil {
						t.Fatal(err)
					}
					after, err := settings.NewService(store).Read(admin(t))
					if err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(before, after) || woken != 0 {
						t.Errorf("the failed save stored %+v (before: %+v) and woke the scheduler %d times", after, before, woken)
					}
					if err := save(admin(t), svc); err != nil {
						t.Errorf("a second save, with the writer free, failed: %v", err)
					}
				})
			})
		}
	}
}

// Another process on the same file (an operator's sqlite3) can hold the write lock for all of busy_timeout. That is no failure of the server either.
func TestAThemeWaitingForAnotherProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cassetta.db")
	open := func() *sqlite.DB {
		db, err := sqlite.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	db, other := open(), open()
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := settings.Seed(t.Context(), store, time.UTC); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(t.Context(), "PRAGMA busy_timeout = 50"); err != nil {
		t.Fatal(err)
	}
	lock, err := other.Write.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := settings.NewService(store)
	if _, err := svc.ChooseTheme(admin(t), "moss"); !errors.Is(err, errs.ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChooseTheme(admin(t), "moss"); err != nil {
		t.Errorf("a save after the lock is gone: %v", err)
	}
}
