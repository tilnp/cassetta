package settings_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// A value from outside the settings API (a backup) is held to the API's rules and stored as the API stores it.
func TestCheck(t *testing.T) {
	for _, tt := range []struct{ key, value, want string }{
		{persistence.SettingTimezone, ` "Europe/Ljubljana" `, `"Europe/Ljubljana"`},
		{persistence.SettingGuestTimeframes, `["all-time", "month"]`, `["month","all-time"]`},
		{persistence.SettingGuestTimeframes, `[]`, `[]`},
		{persistence.SettingGuestHeatmap, `true`, `true`},
		{persistence.SettingGuestShowMore, `false`, `false`},
		{persistence.SettingCoverArt, `false`, `false`},
		{persistence.SettingSyncSchedule, `{"intervalHours": 24, "enabled": false}`, `{"enabled":false,"intervalHours":24}`},
	} {
		if got, err := settings.Check(tt.key, json.RawMessage(tt.value)); err != nil || string(got) != tt.want {
			t.Errorf("%s %s = %s, %v; want %s", tt.key, tt.value, got, err, tt.want)
		}
	}
	for _, tt := range []struct{ key, value string }{
		{persistence.SettingTimezone, `"Mars/Olympus_Mons"`},
		{persistence.SettingTimezone, `"Local"`},
		{persistence.SettingTimezone, `""`},
		{persistence.SettingTimezone, `null`},
		{persistence.SettingTimezone, `7`},
		{persistence.SettingTimezone, ``},
		{persistence.SettingTimezone, `"UTC" "UTC"`},
		{persistence.SettingGuestTimeframes, `["fortnight"]`},
		{persistence.SettingGuestTimeframes, `["month","month"]`},
		{persistence.SettingGuestTimeframes, `null`},
		{persistence.SettingGuestTimeframes, `"month"`},
		{persistence.SettingGuestHeatmap, `null`},
		{persistence.SettingGuestHeatmap, `1`},
		{persistence.SettingCoverArt, `"true"`},
		{persistence.SettingSyncSchedule, `{"enabled":true,"intervalHours":5}`},
		{persistence.SettingSyncSchedule, `{"enabled":true}`},
		{persistence.SettingSyncSchedule, `{"intervalHours":6}`},
		{persistence.SettingSyncSchedule, `null`},
		{persistence.SettingSyncSchedule, `{"enabled":true,"intervalHours":6,"x":1}`},
		{persistence.SettingSyncSchedule, `{"enabled":true,"enabled":true,"intervalHours":6}`},
		{persistence.SettingArtKey, `"key"`},
		{persistence.SettingAdminCredential, `"x"`},
		{persistence.SettingDBGeneration, `1`},
		{"unheard_of", `1`},
	} {
		if got, err := settings.Check(tt.key, json.RawMessage(tt.value)); !errors.Is(err, settings.ErrInvalid) {
			t.Errorf("%s %s = %s, %v; want ErrInvalid", tt.key, tt.value, got, err)
		}
	}
}

// Every default a backup may hold passes its own check.
func TestCheckTakesTheDefaults(t *testing.T) {
	defaults := settings.Defaults(nil)
	for _, key := range []string{
		persistence.SettingTimezone, persistence.SettingGuestTimeframes, persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore,
		persistence.SettingSyncSchedule, persistence.SettingCoverArt,
	} {
		if got, err := settings.Check(key, defaults[key]); err != nil || string(got) != string(defaults[key]) {
			t.Errorf("%s: %s, %v; want %s", key, got, err, defaults[key])
		}
	}
}
