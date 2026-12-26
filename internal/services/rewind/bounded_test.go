package rewind_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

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

// asking counts the most entities described at once.
type asking struct {
	rewind.Store
	most int
}

type askingTx struct {
	persistence.RewindTx
	s *asking
}

func (a *asking) RewindSnapshot(ctx context.Context, fn func(persistence.RewindTx) error) error {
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
