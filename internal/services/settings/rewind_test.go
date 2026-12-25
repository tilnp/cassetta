package settings_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// An installation from before Rewind gets its guest access once, from the kinds its guests may use (ADR-0034). Those are only
// read, and later changes of them, or another start, don't change it again.
func TestRewindAccessFromOldKinds(t *testing.T) {
	for _, c := range []struct {
		name, old string // guest_timeframes as stored; "" on a fresh database
		want      rewind.Access
	}{
		{"a fresh database", "", rewind.AccessFromKinds(timeframe.DefaultGuestKinds())},
		{"nothing for guests", `[]`, rewind.AccessFromKinds(nil)},
		{"no year", `["last-7-days","day","week","month"]`, rewind.AccessFromKinds([]timeframe.Kind{timeframe.Week, timeframe.Month})},
		{"an unknown kind", `["year","fortnight"]`, rewind.AccessFromKinds([]timeframe.Kind{timeframe.Year})},
		{"a damaged list opens nothing", `{"year":true}`, rewind.AccessFromKinds(nil)},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
			set := func(value string) {
				t.Helper()
				if err := store.SetSetting(t.Context(), persistence.SettingGuestTimeframes, json.RawMessage(value)); err != nil {
					t.Fatal(err)
				}
			}
			start := func() rewind.Access {
				t.Helper()
				if err := settings.Seed(t.Context(), store, time.UTC); err != nil {
					t.Fatal(err)
				}
				raw, err := store.Setting(t.Context(), persistence.SettingGuestRewind)
				if err != nil {
					t.Fatal(err)
				}
				var got rewind.Access
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				return got
			}
			if c.old != "" {
				set(c.old)
			}
			if got := start(); got != c.want {
				t.Errorf("Rewind for guests: %+v, want %+v", got, c.want)
			}
			if c.old != "" {
				if kept, err := store.Setting(t.Context(), persistence.SettingGuestTimeframes); err != nil || string(kept) != c.old {
					t.Errorf("guest_timeframes is now %s, %v; want %s", kept, err, c.old)
				}
			}
			set(`["week"]`)
			if got := start(); got != c.want {
				t.Errorf("after a change of the kinds and another start: %+v, want %+v", got, c.want)
			}
		})
	}
}
