package stats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/rewind"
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
// every kind go on to read. Guest kinds come from the setting, and the calendar ones are always hidden (ADR-0014).
func TestGuestTimeframesEnforcedPerKind(t *testing.T) {
	f := newFixture(t)
	if _, err := settings.NewService(f.store).SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{"last-24-hours", "custom", "all-time"}, Heatmap: new(bool), ShowMore: new(bool), Rewind: new(rewind.Access)}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, json.RawMessage(`true`)); err != nil {
		t.Fatal(err)
	}
	shown := []timeframe.Kind{timeframe.Last24Hours, timeframe.Custom, timeframe.AllTime}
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
	if _, err := settings.NewService(f.store).SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{"custom"}, Heatmap: new(bool), ShowMore: new(bool), Rewind: new(rewind.Access)}); err != nil {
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
	if _, err := svc.Heatmap(t.Context(), validQuery(timeframe.Last365Days)); !errors.Is(err, errRead) {
		t.Errorf("a guest, heatmap on: %v, want it read", err)
	}
}

// A guest's top lists stop at the cap (ADR-0012 amendment 2026-12-14): the first 10 entries, or 25 with
// guest_show_more, whatever limit and offset ask; a guest's total is at most the cap. The admin's are uncapped.
// An unreadable guest_show_more fails closed for a guest.
func TestGuestTopListsAreCapped(t *testing.T) {
	f := newFixture(t)
	var ls []listen.Raw
	for i := range 30 {
		ls = append(ls, f.play("2025-03-01 12:00", fmt.Sprintf("A%02d", i), fmt.Sprintf("T%02d", i), fmt.Sprintf("R%02d", i)))
	}
	f.add(ls...)
	charts := map[string]func(context.Context, stats.Query) (stats.Chart, error){
		"artists": f.svc.TopArtists, "tracks": f.svc.TopTracks, "releases": f.svc.TopReleases,
	}
	for name, chart := range charts {
		page := func(ctx context.Context, limit, offset int) (int, int64) {
			t.Helper()
			c, err := chart(ctx, stats.Query{Timeframe: timeframe.AllTime, Limit: limit, Offset: offset})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			return len(c.Entries), c.Total
		}
		f.guestShowMore(`false`)
		for _, tc := range []struct {
			limit, offset, want int
		}{{50, 0, 10}, {5, 0, 5}, {10, 5, 5}, {50, 9, 1}, {50, 10, 0}, {1, 400, 0}} {
			if n, total := page(t.Context(), tc.limit, tc.offset); n != tc.want || total != 10 {
				t.Errorf("%s, a guest, limit %d offset %d: %d entries of %d, want %d of 10", name, tc.limit, tc.offset, n, total, tc.want)
			}
		}
		f.guestShowMore(`true`)
		if n, total := page(t.Context(), 50, 0); n != 25 || total != 25 {
			t.Errorf("%s, a guest with show more: %d of %d, want 25 of 25", name, n, total)
		}
		if n, total := page(t.Context(), 25, 20); n != 5 || total != 25 {
			t.Errorf("%s, a guest with show more, offset 20: %d of %d, want 5 of 25", name, n, total)
		}
		if n, total := page(admin(t), 50, 0); n != 30 || total != 30 {
			t.Errorf("%s, the admin: %d of %d, want 30 of 30", name, n, total)
		}
		f.guestShowMore(`null`)
		if _, err := chart(t.Context(), allTime); err == nil || errors.Is(err, errs.ErrForbidden) {
			t.Errorf("%s, a guest, guest_show_more null: %v, want an error (a 500)", name, err)
		}
		if n, _ := page(admin(t), 50, 0); n != 30 {
			t.Errorf("%s, the admin, guest_show_more null: %d entries", name, n)
		}
	}
}

// The admin's top lists have no cap: 500 is the most entries of one page, not the deepest rank, so the admin pages
// past it and the total counts every entry.
func TestAdminTopListsPagePastTheLimitMaximum(t *testing.T) {
	f := newFixture(t)
	var ls []listen.Raw
	for i := range stats.MaxLimit + 20 {
		ls = append(ls, f.play("2025-03-01 12:00", fmt.Sprintf("A%03d", i), fmt.Sprintf("T%03d", i), fmt.Sprintf("R%03d", i)))
	}
	f.add(ls...)
	charts := map[string]func(context.Context, stats.Query) (stats.Chart, error){
		"artists": f.svc.TopArtists, "tracks": f.svc.TopTracks, "releases": f.svc.TopReleases,
	}
	for name, chart := range charts {
		c, err := chart(admin(t), stats.Query{Timeframe: timeframe.AllTime, Limit: 100, Offset: stats.MaxLimit})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(c.Entries) != 20 || c.Total != int64(stats.MaxLimit+20) {
			t.Errorf("%s, the admin at offset %d: %d entries of %d, want 20 of %d",
				name, stats.MaxLimit, len(c.Entries), c.Total, stats.MaxLimit+20)
		}
	}
}

// guestShowMore stores guest_show_more as the JSON value given.
func (f *fixture) guestShowMore(value string) {
	f.t.Helper()
	if err := f.store.SetSetting(f.t.Context(), persistence.SettingGuestShowMore, json.RawMessage(value)); err != nil {
		f.t.Fatal(err)
	}
}
