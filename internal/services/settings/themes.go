package settings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/theme"
	"github.com/tilnp/cassetta/internal/persistence"
)

// Themes are the admin's own themes and the chosen one (ADR-0035); admin only.
func (s *Service) Themes(ctx context.Context) (theme.Themes, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return theme.Themes{}, fmt.Errorf("settings: %w", err)
	}
	return readThemes(ctx, s.store)
}

// CreateTheme adds a theme of the admin's own and chooses it; admin only. A name or a color that breaks a rule, or one theme too many, is a
// *errs.ValidationError. See write for errs.ErrUnavailable.
func (s *Service) CreateTheme(ctx context.Context, name string, colors theme.Colors) (theme.Themes, error) {
	return s.changeThemes(ctx, checkTheme(name, colors), func(t *theme.Themes) error {
		if len(t.Own) >= theme.MaxOwn {
			return &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "maxItems"}}}
		}
		id := newThemeID()
		for t.Index(id) >= 0 {
			id = newThemeID()
		}
		t.Own = append(t.Own, theme.Own{ID: id, Name: name, Colors: colors})
		t.Active = id
		return nil
	})
}

// ChangeTheme replaces one of the admin's own themes, by the rules of CreateTheme, and chooses it; admin only. errs.ErrNotFound without that one.
func (s *Service) ChangeTheme(ctx context.Context, id, name string, colors theme.Colors) (theme.Themes, error) {
	return s.changeThemes(ctx, checkTheme(name, colors), func(t *theme.Themes) error {
		i := t.Index(id)
		if i < 0 {
			return errs.ErrNotFound
		}
		t.Own[i] = theme.Own{ID: id, Name: name, Colors: colors}
		t.Active = id
		return nil
	})
}

// DeleteTheme deletes one of the admin's own themes; admin only. The default colors follow it when it was the chosen one. errs.ErrNotFound without it.
func (s *Service) DeleteTheme(ctx context.Context, id string) (theme.Themes, error) {
	return s.changeThemes(ctx, nil, func(t *theme.Themes) error {
		i := t.Index(id)
		if i < 0 {
			return errs.ErrNotFound
		}
		t.Own = slices.Delete(t.Own, i, i+1)
		if t.Active == id {
			t.Active = theme.Automatic
		}
		return nil
	})
}

// ChooseTheme chooses theme.Automatic, a built-in theme or one of the admin's own; admin only. Any other is a *errs.ValidationError ("enum").
func (s *Service) ChooseTheme(ctx context.Context, id string) (theme.Themes, error) {
	return s.changeThemes(ctx, nil, func(t *theme.Themes) error {
		if !t.Has(id) {
			return &errs.ValidationError{Fields: []errs.FieldError{{Path: "/theme", Rule: "enum"}}}
		}
		t.Active = id
		return nil
	})
}

// changeThemes reads the themes, changes them and stores them in one write transaction, so that two changes at once both count; broken, if any, refuses the
// change before. It changes no statistics: it bumps no db_generation.
func (s *Service) changeThemes(ctx context.Context, broken []errs.FieldError, change func(*theme.Themes) error) (theme.Themes, error) {
	if err := access.RequireAdmin(ctx); err != nil {
		return theme.Themes{}, fmt.Errorf("settings: %w", err)
	}
	if len(broken) > 0 {
		return theme.Themes{}, &errs.ValidationError{Fields: broken}
	}
	var out theme.Themes
	err := s.write(ctx, func(ctx context.Context) error {
		return s.store.WriteShort(ctx, func(ctx context.Context, tx persistence.Tx) error {
			t, err := readThemes(ctx, tx)
			if err != nil {
				return err
			}
			if err := change(&t); err != nil {
				return err
			}
			out = t
			return tx.SetSetting(ctx, persistence.SettingThemes, mustJSON(t))
		})
	})
	if err != nil {
		return theme.Themes{}, fmt.Errorf("settings: change %s: %w", persistence.SettingThemes, err)
	}
	return out, nil
}

func checkTheme(name string, colors theme.Colors) []errs.FieldError {
	var fields []errs.FieldError
	if rule := theme.NameRule(name); rule != "" {
		fields = append(fields, errs.FieldError{Path: "/name", Rule: rule})
	}
	for _, b := range colors.Broken() {
		fields = append(fields, errs.FieldError{Path: "/colors/" + b.Color, Rule: b.Rule})
	}
	return fields
}

func newThemeID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails (crypto/rand)
	return hex.EncodeToString(b[:])
}

// readThemes reads the setting. One that is unset or malformed is a 500, never a typed error; neither says what it holds.
func readThemes(ctx context.Context, set persistence.SettingReader) (theme.Themes, error) {
	raw, err := set.Setting(ctx, persistence.SettingThemes)
	if errors.Is(err, errs.ErrNotFound) {
		return theme.Themes{}, fmt.Errorf("settings: %s is unset", persistence.SettingThemes)
	}
	if err != nil {
		return theme.Themes{}, fmt.Errorf("settings: read %s: %w", persistence.SettingThemes, err)
	}
	t, err := theme.Parse(raw)
	if err != nil {
		return theme.Themes{}, fmt.Errorf("settings: %s is malformed", persistence.SettingThemes)
	}
	return t, nil
}
