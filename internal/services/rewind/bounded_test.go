package rewind_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domain "github.com/tilnp/cassetta/internal/domain/rewind"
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
