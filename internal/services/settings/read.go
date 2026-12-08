package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Store is what the settings service reads and writes.
type Store interface {
	persistence.SettingsStore
	persistence.AccountStore
}

// Service reads and changes the admin's settings (ADR-0024).
type Service struct {
	store      Store
	onSchedule func() // see OnScheduleChange
}

// NewService returns the settings service.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// Settings are what the admin sees on the settings page.
type Settings struct {
	LBUsername      string           // the current account's; "" before setup
	Timezone        string           // the IANA zone of local_ts
	GuestTimeframes []timeframe.Kind // the kinds guests may use, in canonical order
	SyncSchedule    SyncSchedule
}

// Read returns the settings; admin only (errs.ErrUnauthorized). A setting that is missing or malformed is an
// internal error, never a client one: the defaults are seeded at startup.
func (s *Service) Read(ctx context.Context) (Settings, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return Settings{}, fmt.Errorf("settings: %w", err)
	}
	var out Settings
	a, err := s.store.CurrentAccount(ctx)
	switch {
	case err == nil:
		out.LBUsername = a.LBUsername
	case !errors.Is(err, errs.ErrNotFound):
		return Settings{}, fmt.Errorf("settings: current account: %w", err)
	}
	if err := s.read(ctx, persistence.SettingTimezone, &out.Timezone); err != nil {
		return Settings{}, err
	}
	if err := s.read(ctx, persistence.SettingGuestTimeframes, &out.GuestTimeframes); err != nil {
		return Settings{}, err
	}
	out.GuestTimeframes = timeframe.Canonical(out.GuestTimeframes) // a kind this binary doesn't know shows nothing
	if err := s.read(ctx, persistence.SettingSyncSchedule, &out.SyncSchedule); err != nil {
		return Settings{}, err
	}
	if !out.SyncSchedule.valid() {
		return Settings{}, fmt.Errorf("settings: %s has an invalid interval", persistence.SettingSyncSchedule)
	}
	return out, nil
}

// SetGuestTimeframes stores the timeframe kinds guests may use (ADR-0014) and returns them in canonical order;
// admin only. An unknown kind is a *errs.ValidationError naming the item ("enum"), a repeated one "uniqueItems";
// an empty list is allowed (guests see no statistics), a nil one is "required". Access isn't statistics: the
// change bumps no db_generation.
func (s *Service) SetGuestTimeframes(ctx context.Context, kinds []string) ([]timeframe.Kind, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if kinds == nil {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "/guestTimeframes", Rule: "required"}}}
	}
	var fields []errs.FieldError
	seen := make(map[timeframe.Kind]bool, len(kinds))
	list := make([]timeframe.Kind, 0, len(kinds))
	for i, k := range kinds {
		kind := timeframe.Kind(k)
		path := "/guestTimeframes/" + strconv.Itoa(i)
		switch {
		case !kind.Valid():
			fields = append(fields, errs.FieldError{Path: path, Rule: "enum"})
		case seen[kind]:
			fields = append(fields, errs.FieldError{Path: path, Rule: "uniqueItems"})
		}
		seen[kind] = true
		list = append(list, kind)
	}
	if len(fields) > 0 {
		return nil, &errs.ValidationError{Fields: fields}
	}
	list = timeframe.Canonical(list)
	value, err := json.Marshal(list)
	if err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if err := s.store.SetSetting(ctx, persistence.SettingGuestTimeframes, value); err != nil {
		return nil, fmt.Errorf("settings: store %s: %w", persistence.SettingGuestTimeframes, err)
	}
	return list, nil
}

// read decodes key's value into v. Its errors never wrap the typed ones (an unset setting is no 404).
func (s *Service) read(ctx context.Context, key string, v any) error {
	raw, err := s.store.Setting(ctx, key)
	if errors.Is(err, errs.ErrNotFound) {
		return fmt.Errorf("settings: %s is unset", key)
	}
	if err != nil {
		return fmt.Errorf("settings: read %s: %w", key, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("settings: %s is malformed (%T)", key, err) // the error text may quote the value
	}
	return nil
}
