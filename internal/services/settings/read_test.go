package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func seededStore(t *testing.T) *sqlite.Store {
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
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Seed(t.Context(), store, loc); err != nil {
		t.Fatal(err)
	}
	return store
}

func admin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

func TestReadOnAFreshDatabase(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	got, err := svc.Read(admin(t))
	if err != nil {
		t.Fatal(err)
	}
	got.RewindCards = nil // TestSetRewindCardsRoundTrips, TestRewindCardsSayWhatGuestsGet
	want := settings.Settings{
		Timezone: "Europe/Ljubljana", GuestAccess: settings.GuestAccess{
			Timeframes: timeframe.DefaultGuestKinds(), Heatmap: true, Rewind: rewind.AccessFromKinds(timeframe.DefaultGuestKinds()),
		},
		SyncSchedule: settings.SyncSchedule{Enabled: true, IntervalHours: 6}, CoverArt: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read = %+v, want %+v", got, want)
	}
}

func TestReadAfterSetup(t *testing.T) {
	store := seededStore(t)
	if _, err := store.CreateAccount(t.Context(), "rob", true, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := settings.NewService(store).Read(admin(t))
	if err != nil || got.LBUsername != "rob" {
		t.Fatalf("Read = %+v, %v", got, err)
	}
}

func TestReadIsAdminOnly(t *testing.T) {
	if _, err := settings.NewService(seededStore(t)).Read(t.Context()); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest's Read: %v, want ErrUnauthorized", err)
	}
}

// brokenStore fails the reads Read makes, or stores a malformed timezone.
type brokenStore struct {
	*sqlite.Store
	accountErr, settingErr error
	timezone               json.RawMessage
	guestTimeframes        json.RawMessage
	guestTimeframesUnset   bool
	guestHeatmap           json.RawMessage
	guestShowMore          json.RawMessage
	syncSchedule           json.RawMessage
}

func (b brokenStore) CurrentAccount(ctx context.Context) (persistence.Account, error) {
	if b.accountErr != nil {
		return persistence.Account{}, b.accountErr
	}
	return b.Store.CurrentAccount(ctx)
}

func (b brokenStore) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	if b.settingErr != nil {
		return nil, b.settingErr
	}
	if key == persistence.SettingTimezone && b.timezone != nil {
		return b.timezone, nil
	}
	if key == persistence.SettingGuestTimeframes && b.guestTimeframes != nil {
		return b.guestTimeframes, nil
	}
	if key == persistence.SettingGuestHeatmap && b.guestHeatmap != nil {
		return b.guestHeatmap, nil
	}
	if key == persistence.SettingGuestShowMore && b.guestShowMore != nil {
		return b.guestShowMore, nil
	}
	if key == persistence.SettingSyncSchedule && b.syncSchedule != nil {
		return b.syncSchedule, nil
	}
	if key == persistence.SettingGuestTimeframes && b.guestTimeframesUnset {
		return nil, fmt.Errorf("sqlite: setting: %w", errs.ErrNotFound)
	}
	return b.Store.Setting(ctx, key)
}

// Settings are read one by one, each as Setting has it.
func (b brokenStore) Settings(ctx context.Context, keys ...string) (persistence.Settings, error) {
	out := persistence.Settings{}
	for _, key := range keys {
		v, err := b.Setting(ctx, key)
		switch {
		case err == nil:
			out[key] = v
		case !errors.Is(err, errs.ErrNotFound):
			return nil, err
		}
	}
	return out, nil
}

func TestReadFailures(t *testing.T) {
	boom := errors.New("database is locked")
	for name, st := range map[string]brokenStore{
		"account lookup fails":        {accountErr: boom},
		"setting lookup fails":        {settingErr: boom},
		"timezone unset":              {settingErr: errs.ErrNotFound},
		"timezone not JSON":           {timezone: json.RawMessage(`{`)},
		"timezone not a string":       {timezone: json.RawMessage(`1`)},
		"guest timeframes not a list": {guestTimeframes: json.RawMessage(`"all-time"`)},
		"guest timeframes unset":      {guestTimeframesUnset: true},
		"guest heatmap not a bool":    {guestHeatmap: json.RawMessage(`"yes"`)},
		"guest heatmap null":          {guestHeatmap: json.RawMessage(`null`)},
		"guest show more not a bool":  {guestShowMore: json.RawMessage(`1`)},
		"guest show more null":        {guestShowMore: json.RawMessage(`null`)},
		"sync schedule not an object": {syncSchedule: json.RawMessage(`[]`)},
		"sync schedule interval 5":    {syncSchedule: json.RawMessage(`{"enabled":true,"intervalHours":5}`)},
	} {
		t.Run(name, func(t *testing.T) {
			st.Store = seededStore(t)
			got, err := settings.NewService(st).Read(admin(t))
			if err == nil {
				t.Fatalf("Read = %+v, want an error", got)
			}
			var ve *errs.ValidationError
			if errors.Is(err, errs.ErrNotFound) || errors.As(err, &ve) {
				t.Fatalf("Read: %v, want an internal error (a 500), not a client one", err)
			}
		})
	}
}
