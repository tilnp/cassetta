package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
)

// RewindCard is a card of Rewind in the settings (ADR-0033): whether it is on, and the kinds of period it is on, short to long.
type RewindCard struct {
	Card    rewind.Card
	On      bool
	Periods []RewindCardPeriod
}

// RewindCardPeriod is a card on a kind of period.
type RewindCardPeriod struct {
	Kind timeframe.Kind
	By   timeframe.Kind // what the breakdown's bars are; "" for every other card
	Gate rewind.Gate    // what keeps the card, or a part of it, from guests
}

// SetRewindCards stores which cards of Rewind are off, for everyone, and returns every card; admin only. off is the whole list: a nil one is
// missing, a *errs.ValidationError ("required"); an unknown card names its item ("enum"), and so does a repeated one ("uniqueItems"). It
// changes no statistics: it bumps no db_generation. See write for errs.ErrUnavailable.
func (s *Service) SetRewindCards(ctx context.Context, off []string) ([]RewindCard, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if off == nil {
		return nil, &errs.ValidationError{Fields: []errs.FieldError{{Path: "/off", Rule: "required"}}}
	}
	var fields []errs.FieldError
	for i, name := range off {
		path := "/off/" + strconv.Itoa(i)
		switch {
		case !slices.Contains(rewind.Cards(), rewind.Card(name)):
			fields = append(fields, errs.FieldError{Path: path, Rule: "enum"})
		case slices.Contains(off[:i], name):
			fields = append(fields, errs.FieldError{Path: path, Rule: "uniqueItems"})
		}
	}
	if len(fields) > 0 {
		return nil, &errs.ValidationError{Fields: fields}
	}
	guests, err := s.guests(ctx) // first: when it fails, nothing is stored
	if err != nil {
		return nil, err
	}
	list := slices.DeleteFunc(rewind.Cards(), func(c rewind.Card) bool { return !slices.Contains(off, string(c)) })
	if err := s.write(ctx, func(ctx context.Context) error {
		return s.store.SetSetting(ctx, persistence.SettingRewindCards, mustJSON(list))
	}); err != nil {
		return nil, fmt.Errorf("settings: store %s: %w", persistence.SettingRewindCards, err)
	}
	// The save may have waited for another one, of the guest access. The cards are stored, so if this can't be read, what was read before does.
	if now, err := s.guests(ctx); err == nil {
		guests = now
	}
	return rewindCards(list, guests), nil
}

// readRewindCards reads the cards, those that are off as strictly as Rewind itself does.
func readRewindCards(ctx context.Context, set persistence.SettingReader, guests rewind.Viewer) ([]RewindCard, error) {
	var raw json.RawMessage
	if err := read(ctx, set, persistence.SettingRewindCards, &raw); err != nil {
		return nil, err
	}
	off, err := rewind.ParseSwitchedOff(raw)
	if err != nil {
		return nil, fmt.Errorf("settings: %s is malformed", persistence.SettingRewindCards)
	}
	return rewindCards(off, guests), nil
}

// guests is readGuests of what is stored now.
func (s *Service) guests(ctx context.Context) (rewind.Viewer, error) {
	set, err := s.store.Settings(ctx, persistence.SettingGuestShowMore, persistence.SettingGuestRewind)
	if err != nil {
		return rewind.Viewer{}, fmt.Errorf("settings: read the guest access: %w", err)
	}
	return readGuests(ctx, set)
}

// readGuests is a guest as the stored access has them, to ask what keeps a card from them (rewind.Viewer.Gate).
func readGuests(ctx context.Context, set persistence.SettingReader) (guests rewind.Viewer, err error) {
	if guests.ShowMore, err = readBool(ctx, set, persistence.SettingGuestShowMore); err != nil {
		return rewind.Viewer{}, err
	}
	if guests.Access, err = readRewind(ctx, set); err != nil {
		return rewind.Viewer{}, err
	}
	return guests, nil
}

func rewindCards(off []rewind.Card, guests rewind.Viewer) []RewindCard {
	cards := rewind.Cards()
	out := make([]RewindCard, len(cards))
	for i, c := range cards {
		out[i] = RewindCard{Card: c, On: !slices.Contains(off, c)}
		for _, kind := range c.Kinds() {
			p := RewindCardPeriod{Kind: kind, Gate: guests.Gate(c, kind)}
			if c == rewind.CardBreakdown {
				p.By = rewind.BreakdownBy(kind)
			}
			out[i].Periods = append(out[i].Periods, p)
		}
	}
	return out
}
