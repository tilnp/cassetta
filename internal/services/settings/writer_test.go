package settings_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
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
			_, err := s.SetGuestAccess(ctx, settings.GuestAccessInput{Timeframes: []string{"year"}, Heatmap: &yes, ShowMore: &yes})
			return err
		},
	}
	ends := []struct {
		name  string
		limit time.Duration
		end   func(hangUp, stop context.CancelFunc)
		want  error
	}{
		{"the limit", 200 * time.Millisecond, func(_, _ context.CancelFunc) {}, errs.ErrUnavailable},
		{"a shutdown", time.Hour, func(_, stop context.CancelFunc) { stop() }, errs.ErrUnavailable},
		{"the client hangs up", time.Hour, func(hangUp, _ context.CancelFunc) { hangUp() }, context.Canceled},
	}
	for name, save := range saves {
		for _, c := range ends {
			t.Run(name+"/"+c.name, func(t *testing.T) {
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
				settings.SetWriterWait(svc, c.limit)
				woken := 0
				svc.OnScheduleChange(func() { woken++ })

				held, free, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
				go func() {
					done <- store.Write(t.Context(), func(persistence.Tx) error { close(held); <-free; return nil })
				}()
				<-held
				saved := make(chan error, 1)
				go func() { saved <- save(ctx, svc) }()
				time.Sleep(100 * time.Millisecond) // it waits
				c.end(hangUp, stop)
				select {
				case err := <-saved:
					if !errors.Is(err, c.want) {
						t.Errorf("got %v, want %v", err, c.want)
					}
					close(free)
				case <-time.After(3 * time.Second):
					close(free)
					t.Errorf("the save waited on, then returned %v", <-saved)
				}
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
		}
	}
}
