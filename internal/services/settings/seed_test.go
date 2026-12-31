package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	domaintime "github.com/tilnp/cassetta/internal/domain/time"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

type fakeStore struct {
	persistence.SettingsStore
	seeded map[string]json.RawMessage
	err    error
}

func (f *fakeStore) Setting(context.Context, string) (json.RawMessage, error) {
	return nil, errs.ErrNotFound // a fresh database
}

func (f *fakeStore) SeedSettings(_ context.Context, v map[string]json.RawMessage) error {
	f.seeded = maps.Clone(v)
	return f.err
}

func TestDefaults(t *testing.T) {
	loc, err := domaintime.LoadZone("Europe/Ljubljana")
	if err != nil {
		t.Fatal(err)
	}
	got := settings.Defaults(loc)
	want := map[string]string{
		persistence.SettingTimezone:        `"Europe/Ljubljana"`,
		persistence.SettingKeyVersion:      `1`,
		persistence.SettingDBGeneration:    `0`,
		persistence.SettingSeparators:      `[", ","•"," feat. "," ft. "," featuring "]`,
		persistence.SettingNeverSplit:      `["Tyler, The Creator","Earth, Wind & Fire","Crosby, Stills, Nash & Young"]`,
		persistence.SettingGuestTimeframes: `["last-30-days","last-365-days","all-time"]`,
		persistence.SettingGuestHeatmap:    `true`,
		persistence.SettingGuestShowMore:   `false`,
		persistence.SettingGuestRewind: `{"year":{"enabled":true,"unlimited":false,"lookback":5},"month":{"enabled":true,"unlimited":false,"lookback":12},` +
			`"week":{"enabled":false,"unlimited":false,"lookback":4},"allTime":false,"singleDays":false,"listeningHabits":false}`,
		persistence.SettingRewindCards:  `[]`,
		persistence.SettingSyncSchedule: `{"enabled":true,"intervalHours":6}`,
		persistence.SettingCoverArt:     `true`,
		persistence.SettingThemes:       `{"active":"","own":[]}`,
		persistence.SettingShortcuts:    `true`,
	}
	if len(got) != len(want) {
		t.Fatalf("Defaults has %d keys, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if string(got[k]) != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
	if string(settings.Defaults(nil)[persistence.SettingTimezone]) != `"UTC"` {
		t.Error("a nil location must default to UTC")
	}
}

func TestSeedWritesTheDefaults(t *testing.T) {
	f := &fakeStore{}
	if err := settings.Seed(t.Context(), f, time.UTC); err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(f.seeded, settings.Defaults(time.UTC), func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
		t.Fatalf("seeded %v", f.seeded)
	}
	f.err = errors.New("disk full")
	if err := settings.Seed(t.Context(), f, time.UTC); err == nil {
		t.Fatal("a store error was swallowed")
	}
}
