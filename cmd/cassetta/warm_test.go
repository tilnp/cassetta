package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/art"
	"github.com/tilnp/cassetta/internal/services/ingest"
)

// Every part of the warm-up runs, also after one that failed; a shutdown ends it before the next.
func TestWarmerRunsEveryPart(t *testing.T) {
	boom := errors.New("boom")
	var ran []string
	part := func(name string, err error) func(context.Context) error {
		return func(context.Context) error { ran = append(ran, name); return err }
	}
	if err := (warmer{part("totals", boom), part("rewind", nil)}).Warm(t.Context()); !errors.Is(err, boom) || strings.Join(ran, " ") != "totals rewind" {
		t.Errorf("%v after %v", err, ran)
	}
	ran = nil
	ctx, stop := context.WithCancel(t.Context())
	if err := (warmer{func(context.Context) error { stop(); return nil }, part("rewind", nil)}).Warm(ctx); !errors.Is(err, context.Canceled) || ran != nil {
		t.Errorf("a shutdown: %v after %v", err, ran)
	}
}

// A start warms the cache once the zone check, the names and the covers are done; a failure is logged, a shutdown isn't one.
func TestAStartWarmsTheCache(t *testing.T) {
	dir := t.TempDir()
	db, err := sqlite.Open(t.Context(), dir+"/cassetta.db")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	quiet := slog.New(slog.DiscardHandler)
	covers := art.NewService(store, art.Options{Dir: dir + "/art", Logger: quiet})
	defer covers.Close()
	for name, c := range map[string]struct {
		shutdown bool
		warns    int
	}{"a failure": {false, 1}, "a shutdown": {true, 0}} {
		var log bytes.Buffer
		ctx, stop := context.WithCancel(t.Context())
		rulesDone := make(chan struct{})
		calls := 0
		done := finishLeftovers(ctx, rulesDone, ingest.NewService(store, quiet), covers, joblock.New(dir), warmer{func(context.Context) error {
			select {
			case <-rulesDone:
			default:
				t.Errorf("%s: warmed before the zone check was done", name)
			}
			calls++
			if c.shutdown {
				stop()
			}
			return errors.New("boom")
		}}, slog.New(slog.NewJSONHandler(&log, nil)))
		close(rulesDone)
		<-done
		stop()
		if calls != 1 || strings.Count(log.String(), "warming the statistics at the start failed") != c.warns {
			t.Errorf("%s: warmed %d times, log %s", name, calls, log.String())
		}
	}
}
