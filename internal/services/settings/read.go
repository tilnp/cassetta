package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/boundwait"
)

// Store is what the settings service reads and writes.
type Store interface {
	persistence.SettingsStore
	persistence.AccountStore
	persistence.ShortWriter
}

// Service reads and changes the admin's settings (ADR-0024).
type Service struct {
	store      Store
	onSchedule func() // see OnScheduleChange
	stopping   context.Context
}

// NewService returns the settings service.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// StopWith names the context that is done once the server is told to stop: a save waiting for the database's writer is
// then refused (errs.ErrUnavailable). Call it before the service is used.
func (s *Service) StopWith(stopping context.Context) { s.stopping = stopping }

// write runs a save, which waits for the database's writer at most boundwait.WriterLimit, and not once the server is told
// to stop: then errs.ErrUnavailable, and nothing is stored (ADR-0015).
func (s *Service) write(ctx context.Context, save func(context.Context) error) error {
	return boundwait.Write(ctx, s.stopping, boundwait.WriterLimit, save)
}

// Settings are what the admin sees on the settings page.
type Settings struct {
	LBUsername   string // the current account's; "" before setup
	Timezone     string // the IANA zone of local_ts
	GuestAccess  GuestAccess
	SyncSchedule SyncSchedule
	CoverArt     bool         // whether covers are fetched and shown (ADR-0022)
	RewindCards  []RewindCard // every card of Rewind, in the order of rewind.Cards
}

// GuestAccess is what guests may see (ADR-0014 amendments 2026-12-13 and 2026-12-14).
type GuestAccess struct {
	Timeframes []timeframe.Kind // the kinds guests may use, in canonical order
	Heatmap    bool             // whether guests see the heatmap (plays per day)
	ShowMore   bool             // whether guests may load a top list's top 25 (else its top 10)
	Rewind     rewind.Access    // what guests may see of Rewind (ADR-0034), independent of Timeframes
}

// GuestAccessInput is a change of the guest access as sent: a nil field is missing.
type GuestAccessInput struct {
	Timeframes []string
	Heatmap    *bool
	ShowMore   *bool
	Rewind     *rewind.Access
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
	set, err := s.store.Settings(ctx, persistence.SettingTimezone, persistence.SettingGuestTimeframes, persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore,
		persistence.SettingGuestRewind, persistence.SettingRewindCards, persistence.SettingSyncSchedule, persistence.SettingCoverArt)
	if err != nil {
		return Settings{}, fmt.Errorf("settings: read them: %w", err)
	}
	if err := read(ctx, set, persistence.SettingTimezone, &out.Timezone); err != nil {
		return Settings{}, err
	}
	if err := read(ctx, set, persistence.SettingGuestTimeframes, &out.GuestAccess.Timeframes); err != nil {
		return Settings{}, err
	}
	out.GuestAccess.Timeframes = timeframe.ForGuests(out.GuestAccess.Timeframes) // an unknown kind, or a calendar one of 0.5 and older, shows nothing
	if out.GuestAccess.Heatmap, err = readBool(ctx, set, persistence.SettingGuestHeatmap); err != nil {
		return Settings{}, err
	}
	guests, err := readGuests(ctx, set)
	if err != nil {
		return Settings{}, err
	}
	out.GuestAccess.ShowMore, out.GuestAccess.Rewind = guests.ShowMore, guests.Access
	if out.RewindCards, err = readRewindCards(ctx, set, guests); err != nil {
		return Settings{}, err
	}
	if err := read(ctx, set, persistence.SettingSyncSchedule, &out.SyncSchedule); err != nil {
		return Settings{}, err
	}
	if !out.SyncSchedule.valid() {
		return Settings{}, fmt.Errorf("settings: %s has an invalid interval", persistence.SettingSyncSchedule)
	}
	if out.CoverArt, err = readBool(ctx, set, persistence.SettingCoverArt); err != nil {
		return Settings{}, err
	}
	return out, nil
}

// SetGuestAccess stores what guests may see (ADR-0014 amendments 2026-12-13 and 2026-12-14), its four settings in one
// transaction, and returns it with the kinds in canonical order; admin only. A missing field is a *errs.ValidationError naming it
// ("required"), an unknown kind and a calendar one, which isn't for guests, names its item ("enum"), a repeated one "uniqueItems", a reach
// out of bounds its member ("minimum", "maximum"); an empty list of kinds is
// allowed (guests see no statistics). Access isn't statistics: the change bumps no db_generation.
func (s *Service) SetGuestAccess(ctx context.Context, in GuestAccessInput) (GuestAccess, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return GuestAccess{}, fmt.Errorf("settings: %w", err)
	}
	var fields []errs.FieldError
	if in.Timeframes == nil {
		fields = append(fields, errs.FieldError{Path: "/timeframes", Rule: "required"})
	}
	if in.Heatmap == nil {
		fields = append(fields, errs.FieldError{Path: "/heatmap", Rule: "required"})
	}
	if in.ShowMore == nil {
		fields = append(fields, errs.FieldError{Path: "/showMore", Rule: "required"})
	}
	if in.Rewind == nil {
		fields = append(fields, errs.FieldError{Path: "/rewind", Rule: "required"})
	} else {
		fields = append(fields, reachErrors(*in.Rewind)...)
	}
	seen := make(map[timeframe.Kind]bool, len(in.Timeframes))
	list := make([]timeframe.Kind, 0, len(in.Timeframes))
	for i, k := range in.Timeframes {
		kind := timeframe.Kind(k)
		path := "/timeframes/" + strconv.Itoa(i)
		switch {
		case !slices.Contains(timeframe.GuestKinds(), kind):
			fields = append(fields, errs.FieldError{Path: path, Rule: "enum"})
		case seen[kind]:
			fields = append(fields, errs.FieldError{Path: path, Rule: "uniqueItems"})
		}
		seen[kind] = true
		list = append(list, kind)
	}
	if len(fields) > 0 {
		return GuestAccess{}, &errs.ValidationError{Fields: fields}
	}
	out := GuestAccess{Timeframes: timeframe.ForGuests(list), Heatmap: *in.Heatmap, ShowMore: *in.ShowMore, Rewind: *in.Rewind}
	kinds, err := json.Marshal(out.Timeframes)
	if err != nil {
		return GuestAccess{}, fmt.Errorf("settings: %w", err)
	}
	if err := s.write(ctx, func(ctx context.Context) error {
		return s.store.SetSettings(ctx, map[string]json.RawMessage{
			persistence.SettingGuestTimeframes: kinds,
			persistence.SettingGuestHeatmap:    mustJSON(out.Heatmap),
			persistence.SettingGuestShowMore:   mustJSON(out.ShowMore),
			persistence.SettingGuestRewind:     mustJSON(out.Rewind),
		})
	}); err != nil {
		return GuestAccess{}, fmt.Errorf("settings: store the guest access: %w", err)
	}
	return out, nil
}

// reachErrors names each reach that the settings don't offer.
func reachErrors(a rewind.Access) []errs.FieldError {
	var fields []errs.FieldError
	for _, k := range []struct {
		name  string
		reach int
	}{{"year", a.Year.Previous}, {"month", a.Month.Previous}, {"week", a.Week.Previous}} {
		path := "/rewind/" + k.name + "/lookback"
		switch {
		case k.reach < 0:
			fields = append(fields, errs.FieldError{Path: path, Rule: "minimum"})
		case k.reach > rewind.MaxPrevious:
			fields = append(fields, errs.FieldError{Path: path, Rule: "maximum"})
		}
	}
	return fields
}

// readRewind reads guest_rewind as strictly as a guest's check does, so the admin sees what counts.
func readRewind(ctx context.Context, set persistence.SettingReader) (rewind.Access, error) {
	var raw json.RawMessage
	if err := read(ctx, set, persistence.SettingGuestRewind, &raw); err != nil {
		return rewind.Access{}, err
	}
	a, err := rewind.ParseAccess(raw)
	if err != nil {
		return rewind.Access{}, fmt.Errorf("settings: %s is malformed", persistence.SettingGuestRewind)
	}
	return a, nil
}

// read decodes key's value into v. Its errors never wrap the typed ones (an unset setting is no 404).
func read(ctx context.Context, set persistence.SettingReader, key string, v any) error {
	raw, err := set.Setting(ctx, key)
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

// readBool reads a JSON boolean setting; null is an internal error like a malformed one.
func readBool(ctx context.Context, set persistence.SettingReader, key string) (bool, error) {
	var v *bool
	if err := read(ctx, set, key, &v); err != nil {
		return false, err
	}
	if v == nil {
		return false, fmt.Errorf("settings: %s is null", key)
	}
	return *v, nil
}
