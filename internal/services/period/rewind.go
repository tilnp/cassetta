package period

import (
	"context"
	"errors"
	"fmt"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// errRewindClosed is every refusal of a period of Rewind: it doesn't say why (ADR-0034).
var errRewindClosed = fmt.Errorf("period: this Rewind isn't open to guests: %w", errs.ErrForbidden)

// AuthorizeRewind allows the admin every period of Rewind, and a guest those the guest_rewind setting opens (ADR-0034). It returns
// the caller's Viewer, by which the cards decide what else a guest may see, and which cards are off for everyone (rewind_cards, ADR-0033). A refusal is errs.ErrForbidden, the same for
// every reason. It fails closed like Authorize: an unset or malformed setting is an error (a 500) for a guest, and rewind_cards for the admin too.
func (s *Service) AuthorizeRewind(ctx context.Context, p rewind.Period) (rewind.Viewer, error) {
	set, err := s.rewindSettings(ctx)
	if err != nil {
		return rewind.Viewer{}, err
	}
	v, err := s.rewindViewer(ctx, set)
	if err != nil {
		return rewind.Viewer{}, err
	}
	if !v.May(p) {
		return rewind.Viewer{}, errRewindClosed
	}
	if v.Off, err = rewindCards(ctx, set); err != nil {
		return rewind.Viewer{}, err
	}
	if !v.Admin {
		if v.ShowMore, err = guestBool(ctx, set, persistence.SettingGuestShowMore); err != nil {
			return rewind.Viewer{}, err
		}
	}
	return v, nil
}

// rewindSettings are the settings that decide together what a viewer gets of Rewind, from one state: the guest access of one with the cards
// of another could show a guest what neither does. The admin's need no guest setting.
func (s *Service) rewindSettings(ctx context.Context) (persistence.Settings, error) {
	keys := []string{persistence.SettingTimezone, persistence.SettingRewindCards}
	if access.RoleOf(ctx) != access.Admin {
		keys = append(keys, persistence.SettingGuestRewind, persistence.SettingGuestShowMore)
	}
	set, err := s.store.Settings(ctx, keys...)
	if err != nil {
		return nil, fmt.Errorf("period: read the settings of Rewind: %w", err)
	}
	return set, nil
}

// RewindViewer is what the caller may open of Rewind, with today in the configured zone; not which cards.
func (s *Service) RewindViewer(ctx context.Context) (rewind.Viewer, error) {
	set, err := s.rewindSettings(ctx)
	if err != nil {
		return rewind.Viewer{}, err
	}
	return s.rewindViewer(ctx, set)
}

func (s *Service) rewindViewer(ctx context.Context, set persistence.SettingReader) (rewind.Viewer, error) {
	v := rewind.Viewer{Admin: access.RoleOf(ctx) == access.Admin}
	if !v.Admin {
		var err error
		if v.Access, err = guestRewind(ctx, set); err != nil {
			return rewind.Viewer{}, err
		}
	}
	var err error
	if v.Today, err = s.today(ctx, set); err != nil {
		return rewind.Viewer{}, err
	}
	return v, nil
}

// Today is the local day in the configured zone.
func (s *Service) Today(ctx context.Context) (int64, error) { return s.today(ctx, s.store) }

func (s *Service) today(ctx context.Context, set persistence.SettingReader) (int64, error) {
	loc, err := Zone(ctx, set)
	if err != nil {
		return 0, err
	}
	return timeframe.Today(s.now(), loc), nil
}

// rewindCards reads the cards that are off. Its errors never wrap a typed one: an unset setting is a 500.
func rewindCards(ctx context.Context, set persistence.SettingReader) ([]rewind.Card, error) {
	raw, err := set.Setting(ctx, persistence.SettingRewindCards)
	if errors.Is(err, errs.ErrNotFound) {
		return nil, fmt.Errorf("period: %s is unset", persistence.SettingRewindCards)
	}
	if err != nil {
		return nil, fmt.Errorf("period: read %s: %w", persistence.SettingRewindCards, err)
	}
	off, err := rewind.ParseSwitchedOff(raw)
	if err != nil {
		return nil, fmt.Errorf("period: %s is malformed", persistence.SettingRewindCards)
	}
	return off, nil
}

// guestRewind reads the guest_rewind setting. Its errors never wrap a typed one: an unset setting is a 500.
func guestRewind(ctx context.Context, set persistence.SettingReader) (rewind.Access, error) {
	raw, err := set.Setting(ctx, persistence.SettingGuestRewind)
	if errors.Is(err, errs.ErrNotFound) {
		return rewind.Access{}, fmt.Errorf("period: %s is unset", persistence.SettingGuestRewind) // not a 404
	}
	if err != nil {
		return rewind.Access{}, fmt.Errorf("period: read %s: %w", persistence.SettingGuestRewind, err)
	}
	a, err := rewind.ParseAccess(raw)
	if err != nil {
		return rewind.Access{}, fmt.Errorf("period: %s is malformed", persistence.SettingGuestRewind)
	}
	return a, nil
}
