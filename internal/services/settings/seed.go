// Package settings holds the runtime settings use cases (ADR-0024): their defaults, seeded at startup.
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/theme"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Defaults are the settings of a fresh installation. The timezone comes from CASSETTA_TIMEZONE (ADR-0014); the
// credit rules are credits.DefaultRules (ADR-0008); key_version is the binary's (ADR-0028); guests may use
// timeframe.DefaultGuestKinds and see the heatmap but only the top 10 of a top list (ADR-0014 amendment
// 2026-12-14), and Rewind as rewind.DefaultAccess has it (ADR-0034); every card of Rewind is on (ADR-0033); the sync runs every 6 hours (DefaultSyncSchedule); covers are shown (ADR-0022); no theme
// is chosen and there are none of the admin's own (ADR-0035); the admin's keyboard shortcuts are on (ADR-0036).
func Defaults(tz *time.Location) map[string]json.RawMessage {
	if tz == nil {
		tz = time.UTC
	}
	rules := credits.DefaultRules()
	return map[string]json.RawMessage{
		persistence.SettingTimezone:        mustJSON(tz.String()),
		persistence.SettingKeyVersion:      mustJSON(keys.Version),
		persistence.SettingDBGeneration:    mustJSON(0),
		persistence.SettingSeparators:      mustJSON(rules.Separators),
		persistence.SettingNeverSplit:      mustJSON(rules.NeverSplit),
		persistence.SettingGuestTimeframes: mustJSON(timeframe.DefaultGuestKinds()),
		persistence.SettingGuestHeatmap:    mustJSON(true),
		persistence.SettingGuestShowMore:   mustJSON(false),
		persistence.SettingGuestRewind:     mustJSON(rewind.DefaultAccess()),
		persistence.SettingRewindCards:     mustJSON([]rewind.Card{}),
		persistence.SettingSyncSchedule:    mustJSON(DefaultSyncSchedule()),
		persistence.SettingCoverArt:        mustJSON(true),
		persistence.SettingThemes:          mustJSON(theme.Themes{Own: []theme.Own{}}),
		persistence.SettingShortcuts:       mustJSON(true),
	}
}

// Seed stores every default whose setting is unset; the admin's values stay. What guests may see of Rewind starts from the
// timeframe kinds stored for them, if there are any but no guest_rewind: the installation, or the backup, is older than Rewind (ADR-0034). So
// the calendar kinds, which do nothing else any more, must be stored as they were until then.
func Seed(ctx context.Context, store persistence.SettingsStore, tz *time.Location) error {
	values := Defaults(tz)
	switch raw, err := store.Setting(ctx, persistence.SettingGuestTimeframes); {
	case err == nil:
		var kinds []timeframe.Kind
		if json.Unmarshal(raw, &kinds) != nil {
			kinds = nil // damaged: guests are refused every timeframe, so Rewind opens none either
		}
		values[persistence.SettingGuestRewind] = mustJSON(rewind.AccessFromKinds(kinds))
	case !errors.Is(err, errs.ErrNotFound):
		return fmt.Errorf("settings: seed: %w", err)
	}
	if err := store.SeedSettings(ctx, values); err != nil {
		return fmt.Errorf("settings: seed: %w", err)
	}
	return nil
}

// mustJSON encodes v compactly without HTML escaping ("&" stays as is). Only called with values that always encode.
func mustJSON(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
