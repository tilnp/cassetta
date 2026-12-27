package period_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
)

func address(t *testing.T, a string) rewind.Period {
	t.Helper()
	p, err := rewind.Parse(a)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func setRewind(t *testing.T, store *sqlite.Store, a rewind.Access) {
	t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingGuestRewind, raw); err != nil {
		t.Fatal(err)
	}
}

// A guest is refused in the same way for every reason (ADR-0034): the kind is off, the period is too far back, or it isn't
// available yet: still running or in the future.
func TestGuestRewindWindow(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, at("2026-12-25T12:00:00Z"))
	refusals := map[string]bool{}
	for a, open := range map[string]bool{ // the defaults: 5 years and 12 months back, no weeks, no all time
		"2026": true, "2021": true, "2020": false, "2027": false,
		"2026-11": true, "2025-11": true, "2025-10": false, "2026-12": false, "2027-01": false,
		"2026-W51": false, "2026-W52": false, "all": false,
	} {
		if _, err := svc.AuthorizeRewind(asAdmin(t), address(t, a)); err != nil {
			t.Errorf("the admin is refused %s: %v", a, err)
		}
		switch _, err := svc.AuthorizeRewind(t.Context(), address(t, a)); {
		case open && err != nil:
			t.Errorf("a guest is refused %s: %v", a, err)
		case !open && !errors.Is(err, errs.ErrForbidden):
			t.Errorf("a guest opens %s: %v", a, err)
		case !open:
			refusals[err.Error()] = true
		}
	}
	if len(refusals) != 1 {
		t.Errorf("refusals that say why: %v", refusals)
	}
	setRewind(t, store, rewind.Access{Week: rewind.KindAccess{Enabled: true, Reach: rewind.Reach{Previous: 0}}, AllTime: true, SingleDays: true})
	v, err := svc.AuthorizeRewind(t.Context(), address(t, "2026-W51"))
	if err != nil || v.Admin || !v.Access.SingleDays {
		t.Errorf("the newest week with only weeks and all time on: %+v, %v", v, err)
	}
	if _, err := svc.AuthorizeRewind(t.Context(), address(t, "2026-W52")); !errors.Is(err, errs.ErrForbidden) {
		t.Errorf("a week that is still running: %v", err)
	}
	if _, err := svc.AuthorizeRewind(t.Context(), address(t, "all")); err != nil {
		t.Errorf("all time, though it is on: %v", err)
	}
	if _, err := svc.AuthorizeRewind(t.Context(), address(t, "2026")); !errors.Is(err, errs.ErrForbidden) {
		t.Errorf("the year, though it is off: %v", err)
	}
}

// Today is the configured zone's date, so a period becomes available at local midnight.
func TestGuestRewindWindowFollowsTheZone(t *testing.T) {
	store := seeded(t)
	if err := store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(`"Pacific/Kiritimati"`)); err != nil { // UTC+14
		t.Fatal(err)
	}
	v, err := period.NewService(store, at("2026-12-31T11:00:00Z")).AuthorizeRewind(t.Context(), address(t, "2026-12"))
	if err != nil || v.Today != address(t, "2027").First {
		t.Errorf("December 2026 on the first local day after it: %+v, %v", v, err)
	}
}

// A guest whose setting can't be read gets an error that is no refusal, never the period.
func TestAuthorizeRewindFailsClosed(t *testing.T) {
	for name, raw := range map[string]string{
		"null": `null`, "empty": `{}`, "another type": `true`, "a member missing": `{"year":{"enabled":true,"unlimited":true,"lookback":0}}`,
	} {
		store := seeded(t)
		if err := store.SetSetting(t.Context(), persistence.SettingGuestRewind, json.RawMessage(raw)); err != nil {
			t.Fatal(err)
		}
		svc := period.NewService(store, at("2026-12-25T12:00:00Z"))
		if _, err := svc.AuthorizeRewind(t.Context(), address(t, "2026")); err == nil || errors.Is(err, errs.ErrForbidden) || errors.Is(err, errs.ErrNotFound) {
			t.Errorf("%s: %v, want an internal error", name, err)
		}
		if _, err := svc.AuthorizeRewind(asAdmin(t), address(t, "2026")); err != nil {
			t.Errorf("%s: the admin is refused: %v", name, err)
		}
	}
	svc := period.NewService(oneBroken{SettingsStore: seeded(t), key: persistence.SettingGuestRewind, err: errs.ErrNotFound}, at("2026-12-25T12:00:00Z"))
	if _, err := svc.AuthorizeRewind(t.Context(), address(t, "2026")); err == nil || errors.Is(err, errs.ErrNotFound) || errors.Is(err, errs.ErrForbidden) {
		t.Errorf("unset: %v, want an internal error", err)
	}
	for name, b := range map[string]oneBroken{"unset": {err: errs.ErrNotFound}, "malformed": {value: json.RawMessage(`null`)}} {
		b.SettingsStore, b.key = seeded(t), persistence.SettingRewindCards
		svc = period.NewService(b, at("2026-12-25T12:00:00Z"))
		for who, ctx := range map[string]context.Context{"a guest": t.Context(), "the admin": asAdmin(t)} {
			if _, err := svc.AuthorizeRewind(ctx, address(t, "2025")); err == nil || errors.Is(err, errs.ErrNotFound) || errors.Is(err, errs.ErrForbidden) {
				t.Errorf("%s, the cards that are off %s: %v, want an internal error", who, name, err)
			}
		}
	}
	svc = period.NewService(oneBroken{SettingsStore: seeded(t), key: persistence.SettingGuestShowMore, err: errs.ErrNotFound}, at("2026-12-25T12:00:00Z"))
	if _, err := svc.AuthorizeRewind(t.Context(), address(t, "2025")); err == nil || errors.Is(err, errs.ErrNotFound) || errors.Is(err, errs.ErrForbidden) {
		t.Errorf("without whether guests get the longer lists: %v, want an internal error", err)
	}
	if v, err := svc.AuthorizeRewind(asAdmin(t), address(t, "2025")); err != nil || v.Covers() != rewind.WallCovers {
		t.Errorf("the admin without it: %+v, %v", v, err)
	}
	svc = period.NewService(oneBroken{SettingsStore: seeded(t), key: persistence.SettingTimezone, err: errs.ErrNotFound}, at("2026-12-25T12:00:00Z"))
	if _, err := svc.AuthorizeRewind(asAdmin(t), address(t, "2026")); err == nil || errors.Is(err, errs.ErrNotFound) {
		t.Errorf("without a zone: %v, want an internal error", err)
	}
}

// changing is a store whose settings are changed right after the first read.
type changing struct {
	*sqlite.Store
	change func()
}

func (c *changing) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	defer c.once()
	return c.Store.Setting(ctx, key)
}

func (c *changing) Settings(ctx context.Context, keys ...string) (persistence.Settings, error) {
	defer c.once()
	return c.Store.Settings(ctx, keys...)
}

func (c *changing) once() {
	if c.change != nil {
		c.change()
		c.change = nil
	}
}

// One state of the settings decides: a guest never gets a card by the guest access of one and the cards of another (ADR-0034).
func TestAuthorizeRewindReadsOneState(t *testing.T) {
	store := seeded(t)
	year := rewind.KindAccess{Enabled: true, Reach: rewind.Reach{All: true}}
	setRewind(t, store, rewind.Access{Year: year, ListeningHabits: true})
	if err := store.SetSetting(t.Context(), persistence.SettingRewindCards, json.RawMessage(`["clock"]`)); err != nil {
		t.Fatal(err)
	}
	c := &changing{Store: store, change: func() { // a restore, or two saves
		setRewind(t, store, rewind.Access{Year: year})
		if err := store.SetSetting(t.Context(), persistence.SettingRewindCards, json.RawMessage(`[]`)); err != nil {
			t.Fatal(err)
		}
	}}
	svc := period.NewService(c, at("2026-12-25T12:00:00Z"))
	for _, state := range []string{"before the change", "after it"} {
		v, err := svc.AuthorizeRewind(t.Context(), address(t, "2025"))
		if err != nil || v.Has(rewind.CardClock, "year") {
			t.Errorf("%s a guest gets the clock, which neither state allows: %+v, %v", state, v, err)
		}
	}
}
