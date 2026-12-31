package settings_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// rewindWith is the default of guest_rewind with the first old replaced.
func rewindWith(old, replacement string) string {
	return strings.Replace(string(settings.Defaults(nil)[persistence.SettingGuestRewind]), old, replacement, 1)
}

// ownTheme is a theme of the admin's own as it is stored.
const ownTheme = `{"id":"00112233aabbccdd","name":"Sunset","colors":{"background":"#101010","surface":"#202020","border":"#303030","text":"#f0f0f0","mutedText":"#b0b0b0","accent":"#ff9050"}}`

// A value from outside the settings API (a backup) is held to the API's rules and stored as the API stores it.
func TestCheck(t *testing.T) {
	for _, tt := range []struct{ key, value, want string }{
		{persistence.SettingTimezone, ` "Europe/Ljubljana" `, `"Europe/Ljubljana"`},
		{persistence.SettingGuestTimeframes, `["all-time", "month"]`, `["month","all-time"]`},
		{persistence.SettingGuestTimeframes, `[]`, `[]`},
		{persistence.SettingGuestHeatmap, `true`, `true`},
		{
			persistence.SettingGuestRewind,
			`{"allTime": true, "singleDays": true, "listeningHabits": false, "week": {"lookback": 0, "unlimited": true, "enabled": true},
				"month": {"enabled": false, "unlimited": false, "lookback": 999}, "year": {"enabled": true, "unlimited": false, "lookback": 1}}`,
			`{"year":{"enabled":true,"unlimited":false,"lookback":1},"month":{"enabled":false,"unlimited":false,"lookback":999},` +
				`"week":{"enabled":true,"unlimited":true,"lookback":0},"allTime":true,"singleDays":true,"listeningHabits":false}`,
		},
		{persistence.SettingGuestShowMore, `false`, `false`},
		{persistence.SettingRewindCards, `[ "session", "aCardOfALater", "duo", "duo" ]`, `["duo","session"]`},
		{persistence.SettingRewindCards, `[]`, `[]`},
		{persistence.SettingCoverArt, `false`, `false`},
		{persistence.SettingShortcuts, ` false`, `false`},
		{persistence.SettingThemes, `{"own": [], "active": "moss"}`, `{"active":"moss","own":[]}`},
		{persistence.SettingThemes, `{"active": "aThemeOfALater", "own": [` + ownTheme + `]}`, `{"active":"","own":[` + ownTheme + `]}`},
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
		{persistence.SettingShortcuts, `null`},
		{persistence.SettingShortcuts, `"o"`},
		{persistence.SettingShortcuts, `{"enabled":true}`},
		{persistence.SettingThemes, `null`},
		{persistence.SettingThemes, `{"active":"moss"}`},
		{persistence.SettingThemes, `{"active":"","own":[` + strings.Replace(ownTheme, "#ff9050", "url(x)", 1) + `]}`},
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
		{persistence.SettingRewindCards, `null`},
		{persistence.SettingRewindCards, `{"off":[]}`},
		{persistence.SettingRewindCards, `[1]`},
		{persistence.SettingRewindCards, ``},
		{persistence.SettingGuestRewind, `null`},
		{persistence.SettingGuestRewind, `{}`},
		{persistence.SettingGuestRewind, rewindWith(`"lookback":5`, `"lookback":1000`)},
		{persistence.SettingGuestRewind, rewindWith(`"lookback":5`, `"lookback":-1`)},
		{persistence.SettingGuestRewind, rewindWith(`"lookback":5`, `"lookback":null`)},
		{persistence.SettingGuestRewind, rewindWith(`"lookback":5`, `"lookback":"5"`)},
		{persistence.SettingGuestRewind, rewindWith(`,"lookback":5`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`"unlimited":false,`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`"enabled":true,`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`"allTime":false,`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`"singleDays":false,`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`,"listeningHabits":false`, ``)},
		{persistence.SettingGuestRewind, rewindWith(`"allTime":false`, `"allTime":false,"day":true`)},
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
		persistence.SettingSyncSchedule, persistence.SettingCoverArt, persistence.SettingGuestRewind, persistence.SettingRewindCards,
		persistence.SettingThemes, persistence.SettingShortcuts,
	} {
		if got, err := settings.Check(key, defaults[key]); err != nil || string(got) != string(defaults[key]) {
			t.Errorf("%s: %s, %v; want %s", key, got, err, defaults[key])
		}
	}
}
