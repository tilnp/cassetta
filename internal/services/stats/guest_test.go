package stats_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
	"github.com/tilnp/cassetta/internal/services/stats"
)

// operations are every stats operation, for the tests that hold for all of them.
var operations = map[string]func(*stats.Service, context.Context, stats.Query) error{
	"TopArtists": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.TopArtists(ctx, q)
		return err
	},
	"TopTracks": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.TopTracks(ctx, q)
		return err
	},
	"TopReleases": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.TopReleases(ctx, q)
		return err
	},
	"Heatmap": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.Heatmap(ctx, q)
		return err
	},
	"Totals": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.Totals(ctx, q)
		return err
	},
	"Streaks": func(s *stats.Service, ctx context.Context, q stats.Query) error {
		_, err := s.Streaks(ctx, q)
		return err
	},
}

// validQuery is a query of kind with the parameters it takes.
func validQuery(kind timeframe.Kind) stats.Query {
	qq := stats.Query{Timeframe: kind}
	switch kind {
	case timeframe.Day:
		qq.Anchor = "2025-03-14"
	case timeframe.Week:
		qq.Anchor = "2025-W11"
	case timeframe.Month:
		qq.Anchor = "2025-03"
	case timeframe.Year:
		qq.Anchor = "2025"
	case timeframe.Custom:
		qq.From, qq.To = "2025-03-01", "2025-03-31"
	}
	return qq
}

var errRead = errors.New("a statistic was read")

// unreadable fails every read the stats service makes; any other method isn't expected (the nil Store panics).
type unreadable struct{ stats.Store }

func (unreadable) Setting(context.Context, string) (json.RawMessage, error) { return nil, errRead }
func (unreadable) CurrentAccount(context.Context) (persistence.Account, error) {
	return persistence.Account{}, errRead
}

// A guest's hidden kind is refused (403) by every operation before anything is read; a shown kind and the admin's
// every kind go on to read. Guest kinds come from the setting (ADR-0014).
func TestGuestTimeframesEnforcedPerKind(t *testing.T) {
	f := newFixture(t)
	if _, err := settings.NewService(f.store).SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{"day", "custom", "all-time"}, Heatmap: new(bool), ShowMore: new(bool)}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`true`)); err != nil {
		t.Fatal(err)
	}
	shown := []timeframe.Kind{timeframe.Day, timeframe.Custom, timeframe.AllTime}
	svc := stats.NewService(unreadable{}, period.NewService(f.store, period.Options{}), stats.Options{Now: func() time.Time { return testNow }})
	for name, op := range operations {
		for _, kind := range timeframe.Kinds() {
			err := op(svc, t.Context(), validQuery(kind))
			if slices.Contains(shown, kind) {
				if !errors.Is(err, errRead) {
					t.Errorf("%s, a guest, %s shown: %v, want it read", name, kind, err)
				}
			} else if !errors.Is(err, errs.ErrForbidden) {
				t.Errorf("%s, a guest, %s hidden: %v, want ErrForbidden before any read", name, kind, err)
			}
			if err := op(svc, admin(t), validQuery(kind)); !errors.Is(err, errRead) {
				t.Errorf("%s, the admin, %s: %v, want it read", name, kind, err)
			}
		}
	}
}

// A guest's custom range that isn't whole calendar months is refused (403) by every operation before anything is
// read, even with custom ranges shown, a month-long one included; the admin's goes on to read (ADR-0014 amendment
// 2026-12-13).
func TestGuestCustomRangeIsWholeMonths(t *testing.T) {
	f := newFixture(t)
	if _, err := settings.NewService(f.store).SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{"custom"}, Heatmap: new(bool), ShowMore: new(bool)}); err != nil {
		t.Fatal(err)
	}
	svc := stats.NewService(unreadable{}, period.NewService(f.store, period.Options{}), stats.Options{Now: func() time.Time { return testNow }})
	split := stats.Query{Timeframe: timeframe.Custom, From: "2025-03-14", To: "2025-04-13"}
	for name, op := range operations {
		if err := op(svc, t.Context(), split); !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("%s, a guest, a range split across months: %v, want ErrForbidden before any read", name, err)
		}
		if err := op(svc, admin(t), split); !errors.Is(err, errRead) {
			t.Errorf("%s, the admin, a range split across months: %v, want it read", name, err)
		}
	}
}

// Without guest_heatmap (turned off here; on by default since 2026-12-14) a guest's heatmap is refused (403) for
// every kind before anything is read; the admin's is read. Turned on, a guest's shown kind is read (ADR-0014
// amendment 2026-12-13).
func TestGuestHeatmapNeedsTheSetting(t *testing.T) {
	f := newFixture(t)
	if err := f.store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	svc := stats.NewService(unreadable{}, period.NewService(f.store, period.Options{}), stats.Options{Now: func() time.Time { return testNow }})
	for _, kind := range timeframe.DefaultGuestKinds() {
		if _, err := svc.Heatmap(t.Context(), validQuery(kind)); !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("a guest, %s, heatmap off: %v, want ErrForbidden before any read", kind, err)
		}
		if _, err := svc.Heatmap(admin(t), validQuery(kind)); !errors.Is(err, errRead) {
			t.Errorf("the admin, %s: %v, want it read", kind, err)
		}
	}
	if _, err := svc.Heatmap(t.Context(), stats.Query{Timeframe: "decade"}); errors.Is(err, errs.ErrForbidden) {
		t.Errorf("an unknown kind: %v, want the 400 first", err)
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`true`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Heatmap(t.Context(), validQuery(timeframe.Year)); !errors.Is(err, errRead) {
		t.Errorf("a guest, heatmap on: %v, want it read", err)
	}
}
