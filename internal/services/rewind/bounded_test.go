package rewind_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/rewind"
)

// A catalog, a history or a period that needs too much memory is refused, not computed: the server goes on.
func TestRewindIsBounded(t *testing.T) {
	f := newFixture(t)
	for i := range 300 {
		f.add(f.play("2025-06-14 10:00", "Alpha", fmt.Sprint("Song ", i), "LP"))
	}
	year, err := domain.Parse("2025")
	if err != nil {
		t.Fatal(err)
	}
	for _, maxBytes := range []int{10, 10_000, 40_000} { // too little for the catalog, for the history, for the period
		f.serve(f.store)
		rewind.SetMaxBytes(f.svc, maxBytes)
		if _, err := f.svc.Period(admin(t), year); !errors.Is(err, domain.ErrTooLarge) || !errors.Is(err, errs.ErrUnavailable) {
			t.Errorf("%d bytes: %v", maxBytes, err)
		}
		if err := f.svc.Warm(t.Context()); !errors.Is(err, domain.ErrTooLarge) {
			t.Errorf("%d bytes, warming: %v", maxBytes, err)
		}
	}
	f.serve(f.store)
	if _, err := f.svc.Period(admin(t), year); err != nil {
		t.Error(err)
	}
}

// needs is the least memory with which a new service computes the period.
func (f *fixture) needs(address string) int {
	f.t.Helper()
	p, err := domain.Parse(address)
	if err != nil {
		f.t.Fatal(err)
	}
	return sort.Search(1<<20, func(maxBytes int) bool {
		f.serve(f.store)
		rewind.SetMaxBytes(f.svc, maxBytes)
		_, err := f.svc.Period(admin(f.t), p)
		if err != nil && !errors.Is(err, domain.ErrTooLarge) {
			f.t.Fatal(err)
		}
		return err == nil
	})
}

// The bound is for the whole computation: the period it is compared with counts on top of the period.
func TestTheBoundIsForBothPasses(t *testing.T) {
	f := newFixture(t)
	for i := range 300 {
		song := fmt.Sprint("Song ", i)
		f.add(f.play("2024-06-14 10:00", "Alpha", song, "LP"), f.play("2025-06-14 10:00", "Alpha", song, "LP"))
	}
	alone, both := f.needs("2024"), f.needs("2025")
	if both < alone*3/2 {
		t.Errorf("a year with one before it needs %d bytes, the first year %d", both, alone)
	}
}

// full is a store whose catalog takes all the memory there is.
type full struct{ rewind.Store }

type fullTx struct{ persistence.RewindTx }

func (s full) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	return s.Store.RewindSnapshot(ctx, func(tx persistence.RewindTx) error { return fn(fullTx{tx}) })
}

func (tx fullTx) Catalog(ctx context.Context, maxBytes int) (domain.Catalog, error) {
	cat, err := tx.RewindTx.Catalog(ctx, maxBytes)
	cat.Bytes = maxBytes
	return cat, err
}

// What the catalog takes is no longer there for the passes.
func TestTheBoundIsForTheCatalogToo(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2025-06-14 10:00", "Alpha", "Song", "LP"))
	f.serve(full{f.store})
	year, err := domain.Parse("2025")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Period(admin(t), year); !errors.Is(err, domain.ErrTooLarge) {
		t.Errorf("%v", err)
	}
}

// held is a store whose snapshots wait to be let go, once it is told to hold them.
type held struct {
	rewind.Store
	hold    atomic.Bool
	entered chan struct{} // one for each snapshot held
	release chan struct{} // closed to let them go
}

func (h *held) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	return h.Store.RewindSnapshot(ctx, func(tx persistence.RewindTx) error {
		if h.hold.Load() {
			h.entered <- struct{}{}
			<-h.release
		}
		return fn(tx)
	})
}

// One computation runs at a time: another waits without a snapshot, until its caller leaves or it is its turn.
func TestOneComputationAtATime(t *testing.T) {
	f := newFixture(t)
	f.add(f.play("2024-06-14 10:00", "Alpha", "Song", "LP"), f.play("2025-06-14 10:00", "Alpha", "Song", "LP"))
	store := &held{Store: f.store, entered: make(chan struct{}, 8), release: make(chan struct{})}
	f.serve(store)
	open := func(ctx context.Context, address string) error {
		p, err := domain.Parse(address)
		if err != nil {
			return err
		}
		_, err = f.svc.Period(ctx, p)
		return err
	}
	if err := open(admin(t), "all"); err != nil { // the history is kept from here on
		t.Fatal(err)
	}
	store.hold.Store(true)
	first := make(chan error, 1)
	go func() { first <- open(admin(t), "2024") }()
	<-store.entered

	impatient, cancel := context.WithTimeout(admin(t), 100*time.Millisecond)
	defer cancel()
	if err := open(impatient, "2025"); err == nil {
		t.Error("a second computation didn't wait")
	}
	if n := len(store.entered); n != 0 {
		t.Errorf("%d more snapshots were opened meanwhile", n)
	}

	second := make(chan error, 1)
	go func() { second <- open(admin(t), "2025") }()
	close(store.release)
	for _, done := range []chan error{first, second} {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

// asking counts the snapshots, and the most entities described at once.
type asking struct {
	rewind.Store
	snapshots, most int
}

type askingTx struct {
	persistence.RewindTx
	s *asking
}

func (a *asking) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
	a.snapshots++
	return a.Store.RewindSnapshot(ctx, func(tx persistence.RewindTx) error { return fn(askingTx{tx, a}) })
}

func (a askingTx) Describe(ctx context.Context, kind persistence.Kind, r persistence.StatsRange, ids []int64) (map[int64]persistence.ChartEntry, error) {
	a.s.most = max(a.s.most, len(ids))
	return a.RewindTx.Describe(ctx, kind, r, ids)
}

// Very many artists can reach a milestone in one second: the first of them by name are found without having all names in memory.
func TestMilestonesOfManyEquals(t *testing.T) {
	const artists = 700
	f := newFixture(t)
	all := make([]string, artists)
	for i := range all {
		all[i] = fmt.Sprintf("Artist %03d", artists-1-i)
	}
	for some := range slices.Chunk(all, 100) { // seven listens at a time, each with a hundred of them
		f.add(f.times(100, with(f.play("2025-06-14 10:00", "", "Song", "LP"), some...))...)
	}
	store := &asking{Store: f.store}
	f.serve(store)
	year, err := domain.Parse("2025")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Period(admin(t), year)
	if err != nil {
		t.Fatal(err)
	}
	var first []string
	for _, m := range got.Reached.Artists {
		first = append(first, m.Entry.Name)
	}
	if want := "[Artist 000 Artist 001 Artist 002]"; fmt.Sprint(first) != want {
		t.Errorf("%v, want %s", first, want)
	}
	if store.most > 300 {
		t.Errorf("%d entities were described at once", store.most)
	}
}

// Switching a card off or on computes nothing: no snapshot is read, and the data's generation stays (ADR-0033).
func TestSwitchingComputesNothing(t *testing.T) {
	f := newFixture(t)
	f.add(f.times(20, f.play("2025-06-14 10:00", "Alpha", "Song", "LP"))...)
	f.guests(everything)
	store := &asking{Store: f.store}
	f.serve(store)
	generation := func() string {
		t.Helper()
		raw, err := f.store.Setting(t.Context(), persistence.SettingDBGeneration)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if f.open(admin(t), "2025").Clock == nil || store.snapshots == 0 {
		t.Fatalf("no clock, or no snapshot (%d): the test proves nothing", store.snapshots)
	}
	snapshots, gen := store.snapshots, generation()
	for _, off := range []string{`["clock"]`, `[]`, `["clock","session"]`} {
		if err := f.store.SetSetting(t.Context(), persistence.SettingRewindCards, json.RawMessage(off)); err != nil {
			t.Fatal(err)
		}
		for name, ctx := range map[string]context.Context{"the admin": admin(t), "a guest": t.Context()} {
			if got := f.open(ctx, "2025"); (got.Clock == nil) != strings.Contains(off, "clock") {
				t.Errorf("%s with %s off: %v", name, off, got.Clock)
			}
		}
	}
	if store.snapshots != snapshots || generation() != gen {
		t.Errorf("%d more snapshots, generation %s, was %s", store.snapshots-snapshots, generation(), gen)
	}
}
