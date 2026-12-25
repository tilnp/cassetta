// Package settings holds the runtime settings use cases (ADR-0024): their defaults, seeded at startup.
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Defaults are the settings of a fresh installation. The timezone comes from CASSETTA_TIMEZONE (ADR-0014); the
// credit rules are credits.DefaultRules (ADR-0008); key_version is the binary's (ADR-0028); guests may use
// timeframe.DefaultGuestKinds and see the heatmap but only the top 10 of a top list (ADR-0014 amendment
// 2026-12-14); the sync runs every 6 hours (DefaultSyncSchedule); covers are shown (ADR-0022).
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
		persistence.SettingSyncSchedule:    mustJSON(DefaultSyncSchedule()),
		persistence.SettingCoverArt:        mustJSON(true),
	}
}

// Seed stores every default whose setting is unset; the admin's values stay.
func Seed(ctx context.Context, store persistence.SettingsStore, tz *time.Location) error {
	if err := store.SeedSettings(ctx, Defaults(tz)); err != nil {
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
