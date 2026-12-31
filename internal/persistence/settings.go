package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// Setting keys (docs/schema.md). Every value is JSON.
const (
	SettingTimezone = "timezone" // the IANA zone of local_ts (ADR-0014)
	// SettingTimezoneRules is the domain/time.ZoneRules local_ts was computed with (ADR-0014); unset before the
	// first startup or zone change. A binary whose fingerprint of the zone differs rebuilds local_ts at startup.
	SettingTimezoneRules = "timezone_rules"
	SettingKeyVersion    = "key_version"   // the keys.Version the catalog was derived with (ADR-0028)
	SettingDBGeneration  = "db_generation" // bumped by every stats-changing write (ADR-0013)
	SettingSeparators    = "separators"    // the credit separators (ADR-0008)
	SettingNeverSplit    = "never_split"   // artist names that contain a separator but are one artist (ADR-0008)
	// SettingGuestTimeframes lists the timeframe kinds guests may use (ADR-0014, ADR-0015). A calendar kind in it is from 0.5 or older, opens
	// nothing, and goes with the next save.
	SettingGuestTimeframes = "guest_timeframes"
	// SettingGuestHeatmap is whether guests may see the heatmap, plays per day (a JSON boolean; ADR-0014 amendment
	// 2026-12-13).
	SettingGuestHeatmap = "guest_heatmap"
	// SettingGuestShowMore is whether guests may load a top list's top 25, not only its top 10 (a JSON boolean;
	// ADR-0012 amendment 2026-12-14).
	SettingGuestShowMore = "guest_show_more"
	// SettingGuestRewind is what guests may see of Rewind (a JSON domain/rewind.Access; ADR-0034).
	SettingGuestRewind = "guest_rewind"
	// SettingRewindCards lists the cards of Rewind that the admin switched off, for everyone (a JSON list of domain/rewind.Card; ADR-0033).
	SettingRewindCards = "rewind_cards"
	// SettingSyncSchedule is whether and how often the ListenBrainz sync runs (ADR-0017): {enabled, intervalHours}.
	SettingSyncSchedule = "sync_schedule"
	// SettingCoversGeneration is the db_generation the covers were computed at (ADR-0022); at another one, or unset, they
	// are computed again.
	SettingCoversGeneration = "covers_generation"
	// SettingThemes are the admin's own themes and which theme is chosen (a JSON domain/theme.Themes; ADR-0035).
	SettingThemes = "themes"
	// SettingShortcuts is whether the admin's keyboard shortcuts are on (a JSON boolean; ADR-0036). A guest's are their browser's.
	SettingShortcuts = "keyboard_shortcuts"
	// SettingCoverArt is whether covers are fetched and shown (a JSON boolean; ADR-0022).
	SettingCoverArt = "cover_art"
	// SettingArtKey is the key that signs the covers' addresses (ADR-0022): 32 random bytes in base64. A secret: never
	// logged, sent or backed up (ADR-0019).
	SettingArtKey = "art_key"
	// SettingLastRestore is the restore this database comes from (services/backup, ADR-0019); unset without one.
	SettingLastRestore = "last_restore"
	// SettingAdminPasswordHash is the argon2id hash of the admin's password as a PHC string (ADR-0015). A secret: never logged, sent or
	// backed up (ADR-0019). PasswordStore reads and writes it, always with SettingAdminCredential.
	SettingAdminPasswordHash = "admin_password_hash" //nolint:gosec // a setting key, not a credential
	// SettingAdminCredential is the SHA-256 of the password hash the sessions belong to (ADR-0015): with another one at
	// startup every session ends. Every start with a password has written it since 0.1.
	SettingAdminCredential = "admin_credential" //nolint:gosec // a setting key, not a credential
)

// SettingReader reads one setting: the store as it is now, or Settings as they were at one moment.
type SettingReader interface {
	// Setting returns key's value; errs.ErrNotFound when it is unset.
	Setting(ctx context.Context, key string) (json.RawMessage, error)
}

// Settings are settings read at one moment, by their keys.
type Settings map[string]json.RawMessage

// Setting returns key's value; errs.ErrNotFound when it was unset, or wasn't asked for.
func (s Settings) Setting(_ context.Context, key string) (json.RawMessage, error) {
	v, ok := s[key]
	if !ok {
		return nil, fmt.Errorf("persistence: setting %s: %w", key, errs.ErrNotFound)
	}
	return v, nil
}

// SettingsStore reads and writes runtime settings (ADR-0024).
type SettingsStore interface {
	SettingReader
	// Settings returns the values of the keys that are set, all from one state: settings that decide something together are read so, as a
	// restore or another save may change them between two reads.
	Settings(ctx context.Context, keys ...string) (Settings, error)
	// SetSetting stores key's value, which must be valid JSON. It never bumps db_generation: a setting that
	// changes statistics does so through the job that applies it (ADR-0013).
	SetSetting(ctx context.Context, key string, value json.RawMessage) error
	// SetSettings stores every value, each valid JSON, in one transaction: all of them or none. Like SetSetting, it
	// never bumps db_generation.
	SetSettings(ctx context.Context, values map[string]json.RawMessage) error
	// SeedSettings stores, in one transaction, each value whose key is unset; keys already set keep their value.
	SeedSettings(ctx context.Context, values map[string]json.RawMessage) error
}

// SettingsTx reads and writes settings inside a write transaction.
type SettingsTx interface {
	// Setting is key's value as this transaction sees it; errs.ErrNotFound when it is unset.
	Setting(ctx context.Context, key string) (json.RawMessage, error)
	// SetSetting stores key's value, which must be valid JSON; it commits or rolls back with the transaction.
	SetSetting(ctx context.Context, key string, value json.RawMessage) error
}
