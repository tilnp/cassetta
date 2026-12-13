package period_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func seeded(t *testing.T) *sqlite.Store {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := settings.Seed(t.Context(), store, time.UTC); err != nil {
		t.Fatal(err)
	}
	return store
}

func asAdmin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// spec is a parsed timeframe of kind; a custom range spans March 2025, a month.
func spec(t *testing.T, kind timeframe.Kind) timeframe.Spec {
	t.Helper()
	var anchor, from, to string
	switch kind {
	case timeframe.Day:
		anchor = "2025-03-14"
	case timeframe.Week:
		anchor = "2025-W11"
	case timeframe.Month:
		anchor = "2025-03"
	case timeframe.Year:
		anchor = "2025"
	case timeframe.Custom:
		from, to = "2025-03-01", "2025-03-31"
	}
	s, err := timeframe.Parse(kind, anchor, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func custom(t *testing.T, from, to string) timeframe.Spec {
	t.Helper()
	s, err := timeframe.Parse(timeframe.Custom, "", from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func setGuestKinds(t *testing.T, store *sqlite.Store, kinds ...string) {
	t.Helper()
	if kinds == nil {
		kinds = []string{} // none shown
	}
	if _, err := settings.NewService(store).SetGuestAccess(asAdmin(t), settings.GuestAccessInput{Timeframes: kinds, Heatmap: new(bool)}); err != nil {
		t.Fatal(err)
	}
}

// Per kind: a guest may use it only when the setting shows it; the admin always may.
func TestAuthorizePerKind(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store)
	check := func(shown []timeframe.Kind) {
		t.Helper()
		for _, k := range timeframe.Kinds() {
			err := svc.Authorize(t.Context(), spec(t, k))
			if slices.Contains(shown, k) {
				if err != nil {
					t.Errorf("a guest, %s shown: %v, want allowed", k, err)
				}
			} else if !errors.Is(err, errs.ErrForbidden) {
				t.Errorf("a guest, %s hidden: %v, want ErrForbidden", k, err)
			}
			if err := svc.Authorize(asAdmin(t), spec(t, k)); err != nil {
				t.Errorf("the admin, %s: %v, want allowed", k, err)
			}
		}
	}
	check(timeframe.DefaultGuestKinds())
	setGuestKinds(t, store, "day", "custom")
	check([]timeframe.Kind{timeframe.Day, timeframe.Custom})
	setGuestKinds(t, store)
	check(nil)
	var all []string
	for _, k := range timeframe.Kinds() {
		all = append(all, string(k))
	}
	setGuestKinds(t, store, all...)
	check(timeframe.Kinds())
}

func TestAuthorizeRefusesAnUnknownKind(t *testing.T) {
	svc := period.NewService(seeded(t))
	for _, ctx := range []context.Context{t.Context(), asAdmin(t)} {
		for _, k := range []timeframe.Kind{"", "decade", "All-Time"} {
			var ve *errs.ValidationError
			if err := svc.Authorize(ctx, timeframe.Spec{Kind: k}); !errors.As(err, &ve) ||
				ve.Fields[0] != (errs.FieldError{Path: "timeframe", Rule: "enum"}) {
				t.Fatalf("kind %q (%s): %v, want a 400 naming timeframe", k, access.RoleOf(ctx), err)
			}
		}
	}
}

// brokenStore fails or corrupts the guest_timeframes read.
type brokenStore struct {
	persistence.SettingsStore
	value json.RawMessage
	err   error
}

func (b brokenStore) Setting(context.Context, string) (json.RawMessage, error) { return b.value, b.err }

// Fail closed: when the setting can't be read, a guest is refused with an error (a 500), never let through. A kind
// the binary doesn't know in the stored list shows nothing.
func TestAuthorizeFailsClosed(t *testing.T) {
	for name, st := range map[string]brokenStore{
		"read fails": {err: errors.New("database is locked")},
		"unset":      {err: errs.ErrNotFound},
		"not JSON":   {value: json.RawMessage(`[`)},
		"not a list": {value: json.RawMessage(`"all-time"`)},
	} {
		t.Run(name, func(t *testing.T) {
			err := period.NewService(st).Authorize(t.Context(), spec(t, timeframe.AllTime))
			var ve *errs.ValidationError
			if err == nil || errors.Is(err, errs.ErrNotFound) || errors.As(err, &ve) {
				t.Fatalf("Authorize = %v, want an internal error", err)
			}
			if err := period.NewService(st).Authorize(asAdmin(t), spec(t, timeframe.Day)); err != nil {
				t.Fatalf("the admin reads no setting: %v", err)
			}
		})
	}
	st := brokenStore{value: json.RawMessage(`["decade","year"]`)}
	if err := period.NewService(st).Authorize(t.Context(), spec(t, timeframe.Year)); err != nil {
		t.Fatalf("a known kind next to an unknown one: %v", err)
	}
}

// A guest's custom range spans at least a month (ADR-0014 amendment 2026-12-13); a shorter one is refused even when
// custom ranges are shown. The admin may use any range.
func TestAuthorizeGuestCustomRangeSpansAMonth(t *testing.T) {
	store := seeded(t)
	setGuestKinds(t, store, "custom")
	svc := period.NewService(store)
	for _, c := range []struct {
		from, to string
		allowed  bool
	}{
		{"2025-03-14", "2025-04-13", true},
		{"2025-03-01", "2025-12-31", true},
		{"2025-03-14", "2025-04-12", false},
		{"2025-03-14", "2025-03-14", false},
	} {
		err := svc.Authorize(t.Context(), custom(t, c.from, c.to))
		if c.allowed && err != nil {
			t.Errorf("a guest, %s to %s: %v, want allowed", c.from, c.to, err)
		}
		if !c.allowed && !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("a guest, %s to %s: %v, want ErrForbidden", c.from, c.to, err)
		}
		if err := svc.Authorize(asAdmin(t), custom(t, c.from, c.to)); err != nil {
			t.Errorf("the admin, %s to %s: %v, want allowed", c.from, c.to, err)
		}
	}
}

func setGuestHeatmap(t *testing.T, store *sqlite.Store, on bool) {
	t.Helper()
	v, _ := json.Marshal(on)
	if err := store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, v); err != nil {
		t.Fatal(err)
	}
}

// The heatmap shows plays per day, so a guest sees it only when guest_heatmap is on (off on a new installation);
// the admin always does (ADR-0014 amendment 2026-12-13).
func TestAuthorizeHeatmap(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store)
	if err := svc.AuthorizeHeatmap(t.Context()); !errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("a guest, by default: %v, want ErrForbidden", err)
	}
	if err := svc.AuthorizeHeatmap(asAdmin(t)); err != nil {
		t.Fatalf("the admin: %v", err)
	}
	setGuestHeatmap(t, store, true)
	if err := svc.AuthorizeHeatmap(t.Context()); err != nil {
		t.Fatalf("a guest, turned on: %v", err)
	}
	setGuestHeatmap(t, store, false)
	if err := svc.AuthorizeHeatmap(t.Context()); !errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("a guest, turned off: %v, want ErrForbidden", err)
	}
}

// Fail closed: an unreadable guest_heatmap is an error (a 500) for a guest, never the heatmap; the admin reads none.
func TestAuthorizeHeatmapFailsClosed(t *testing.T) {
	for name, st := range map[string]brokenStore{
		"read fails": {err: errors.New("database is locked")},
		"unset":      {err: errs.ErrNotFound},
		"not JSON":   {value: json.RawMessage(`tru`)},
		"not a bool": {value: json.RawMessage(`"true"`)},
		"a null":     {value: json.RawMessage(`null`)},
	} {
		t.Run(name, func(t *testing.T) {
			err := period.NewService(st).AuthorizeHeatmap(t.Context())
			if err == nil || errors.Is(err, errs.ErrNotFound) || errors.Is(err, errs.ErrForbidden) {
				t.Fatalf("AuthorizeHeatmap = %v, want an internal error", err)
			}
			if err := period.NewService(st).AuthorizeHeatmap(asAdmin(t)); err != nil {
				t.Fatalf("the admin reads no setting: %v", err)
			}
		})
	}
}
