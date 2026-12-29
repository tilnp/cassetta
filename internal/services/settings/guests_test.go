package settings_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// What guests may open in Rewind once a version without the calendar periods of the statistics API has started: on a new installation, and after
// an upgrade from every older version (ADR-0034). The databases of 0.1, 0.2 and 0.3 have guest_timeframes and no guest_rewind, those of 0.4
// and 0.5 have both. The answers are what 0.5 gives, written out, so no change of a default can move them unseen.
func TestRewindForGuestsAfterAStart(t *testing.T) {
	const closed = `{"year":{"enabled":false,"unlimited":false,"lookback":5},"month":{"enabled":false,"unlimited":false,"lookback":12},` +
		`"week":{"enabled":false,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`
	for _, c := range []struct {
		name, kinds, rewind string // as stored before the start; "" is unset
		want                string // what guests may open
		stored              string // guest_rewind after the start
	}{
		{
			"a new installation", "", "", "[year from 2021 month from 2025-11]",
			`{"year":{"enabled":true,"unlimited":false,"lookback":5},"month":{"enabled":true,"unlimited":false,"lookback":12},` +
				`"week":{"enabled":false,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`,
		},
		{
			"0.3 with its defaults", `["last-30-days","last-365-days","month","year","all-time"]`, "", "[year from 2021 month from 2025-11]",
			`{"year":{"enabled":true,"unlimited":false,"lookback":5},"month":{"enabled":true,"unlimited":false,"lookback":12},` +
				`"week":{"enabled":false,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`,
		},
		{
			"0.3 with weeks and no years", `["day","week","month"]`, "", "[month from 2025-11 week from 2026-W48]",
			`{"year":{"enabled":false,"unlimited":false,"lookback":5},"month":{"enabled":true,"unlimited":false,"lookback":12},` +
				`"week":{"enabled":true,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`,
		},
		{"0.3 with only rolling periods", `["last-30-days","all-time"]`, "", "[]", closed},
		{"0.3 with nothing for guests", `[]`, "", "[]", closed},
		{"0.3 with a damaged list", `{"year":true}`, "", "[]", closed},
		{
			"0.5 with choices of its own", `["last-30-days","month","year"]`,
			`{"year":{"enabled":false,"unlimited":false,"lookback":9},"month":{"enabled":true,"unlimited":true,"lookback":3},` +
				`"week":{"enabled":true,"unlimited":false,"lookback":0},"allTime":true,"singleDays":true,"listeningHabits":false}`,
			"[all-time month week from 2026-W52]",
			`{"year":{"enabled":false,"unlimited":false,"lookback":9},"month":{"enabled":true,"unlimited":true,"lookback":3},` +
				`"week":{"enabled":true,"unlimited":false,"lookback":0},"allTime":true,"singleDays":true,"listeningHabits":false}`,
		},
		{"0.5 with Rewind closed, the calendar periods on", `["month","year"]`, closed, "[]", closed},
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
			for key, value := range map[string]string{persistence.SettingGuestTimeframes: c.kinds, persistence.SettingGuestRewind: c.rewind} {
				if value == "" {
					continue
				}
				if err := store.SetSetting(t.Context(), key, json.RawMessage(value)); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 { // another start changes nothing
				if err := settings.Seed(t.Context(), store, time.UTC); err != nil {
					t.Fatal(err)
				}
				if raw, err := store.Setting(t.Context(), persistence.SettingGuestRewind); err != nil || string(raw) != c.stored {
					t.Errorf("guest_rewind = %s, %v; want %s", raw, err, c.stored)
				}
				if raw, err := store.Setting(t.Context(), persistence.SettingGuestTimeframes); c.kinds != "" && (err != nil || string(raw) != c.kinds) {
					t.Errorf("guest_timeframes = %s, %v; want it as it was, %s", raw, err, c.kinds)
				}
			}
			now := func() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }
			guest, err := period.NewService(store, period.Options{Now: now}).RewindViewer(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, o := range guest.Openings() {
				s := string(o.Kind)
				if o.From != nil {
					s += " from " + o.From.String()
				}
				got = append(got, s)
			}
			if fmt.Sprint(got) != c.want {
				t.Errorf("guests may open %v, want %s", got, c.want)
			}
		})
	}
}
