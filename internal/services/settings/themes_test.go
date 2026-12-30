package settings_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/theme"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

var sunset = theme.Colors{Background: "#101010", Surface: "#202020", Border: "#303030", Text: "#f0f0f0", MutedText: "#b0b0b0", Accent: "#ff9050"}

func names(t theme.Themes) []string {
	var out []string
	for _, o := range t.Own {
		out = append(out, o.Name)
	}
	return out
}

// The admin's themes from none to none (ADR-0035): saving one chooses it, deleting the chosen one leaves the default colors, and no statistic changes.
func TestThemes(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	generation, err := store.DBGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// step checks an answer and that the same is stored.
	step := func(what string, got theme.Themes, err error, active string, own ...string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got.Active != active || !slices.Equal(names(got), own) {
			t.Errorf("%s: %q chosen of %q, want %q of %q", what, got.Active, names(got), active, own)
		}
		if read, err := svc.Themes(admin(t)); err != nil || !reflect.DeepEqual(read, got) {
			t.Errorf("%s: read %+v, %v; want %+v", what, read, err, got)
		}
	}
	got, err := svc.Themes(admin(t))
	step("a fresh database", got, err, "")

	got, err = svc.ChooseTheme(admin(t), "moss")
	step("a built-in one chosen", got, err, "moss")
	got, err = svc.CreateTheme(admin(t), "Sunset", sunset)
	if err != nil {
		t.Fatal(err)
	}
	first := got.Own[0].ID
	step("one created", got, err, first, "Sunset")
	if got.Own[0].Colors != sunset {
		t.Errorf("stored as %+v", got.Own[0].Colors)
	}
	got, err = svc.CreateTheme(admin(t), "Sunset", sunset) // two may have the same name
	if err != nil {
		t.Fatal(err)
	}
	second := got.Own[1].ID
	step("another", got, err, second, "Sunset", "Sunset")

	darker := sunset
	darker.Background = "#000000"
	got, err = svc.ChangeTheme(admin(t), first, "Late sunset", darker)
	step("the first changed", got, err, first, "Late sunset", "Sunset")
	if got.Own[0].Colors != darker || got.Own[1].Colors != sunset {
		t.Errorf("changed to %+v", got.Own)
	}
	got, err = svc.DeleteTheme(admin(t), second)
	step("another than the chosen one deleted", got, err, first, "Late sunset")
	got, err = svc.DeleteTheme(admin(t), first)
	step("the chosen one deleted", got, err, theme.Automatic)

	if after, err := store.DBGeneration(t.Context()); err != nil || after != generation {
		t.Errorf("db_generation %d, %v; want %d as before", after, err, generation)
	}
}

// What is refused changes nothing.
func TestThemesRefused(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	had, err := svc.CreateTheme(admin(t), "Sunset", sunset)
	if err != nil {
		t.Fatal(err)
	}
	id := had.Own[0].ID
	unreadable, css := sunset, sunset
	unreadable.Text, css.Accent = "#111111", "url(x)"
	field := func(path, rule string) []errs.FieldError { return []errs.FieldError{{Path: path, Rule: rule}} }
	for name, c := range map[string]struct {
		do   func() (theme.Themes, error)
		want []errs.FieldError // nil: errs.ErrNotFound
	}{
		"create without a name":   {func() (theme.Themes, error) { return svc.CreateTheme(admin(t), "", sunset) }, field("/name", "minLength")},
		"create with a long name": {func() (theme.Themes, error) { return svc.CreateTheme(admin(t), strings.Repeat("x", 41), sunset) }, field("/name", "maxLength")},
		"create unreadable":       {func() (theme.Themes, error) { return svc.CreateTheme(admin(t), "X", unreadable) }, field("/colors/text", "contrast")},
		"create with CSS":         {func() (theme.Themes, error) { return svc.CreateTheme(admin(t), "X", css) }, field("/colors/accent", "pattern")},
		"change to a hidden character": {func() (theme.Themes, error) { return svc.ChangeTheme(admin(t), id, "X\u200b", unreadable) }, []errs.FieldError{
			{Path: "/name", Rule: "pattern"}, {Path: "/colors/text", Rule: "contrast"},
		}},
		"change none":          {func() (theme.Themes, error) { return svc.ChangeTheme(admin(t), "0000000000000000", "X", sunset) }, nil},
		"change a built-in":    {func() (theme.Themes, error) { return svc.ChangeTheme(admin(t), "moss", "X", sunset) }, nil},
		"delete none":          {func() (theme.Themes, error) { return svc.DeleteTheme(admin(t), "0000000000000000") }, nil},
		"delete a built-in":    {func() (theme.Themes, error) { return svc.DeleteTheme(admin(t), "moss") }, nil},
		"choose none":          {func() (theme.Themes, error) { return svc.ChooseTheme(admin(t), "plaid") }, field("/theme", "enum")},
		"choose without an id": {func() (theme.Themes, error) { return svc.ChooseTheme(admin(t), "") }, field("/theme", "enum")},
	} {
		_, err := c.do()
		var invalid *errs.ValidationError
		if c.want == nil && !errors.Is(err, errs.ErrNotFound) || c.want != nil && (!errors.As(err, &invalid) || !slices.Equal(invalid.Fields, c.want)) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	for name, do := range map[string]func() error{
		"read":   func() error { _, err := svc.Themes(t.Context()); return err },
		"create": func() error { _, err := svc.CreateTheme(t.Context(), "", css); return err },
		"change": func() error { _, err := svc.ChangeTheme(t.Context(), id, "X", sunset); return err },
		"delete": func() error { _, err := svc.DeleteTheme(t.Context(), id); return err },
		"choose": func() error { _, err := svc.ChooseTheme(t.Context(), "moss"); return err },
	} {
		if err := do(); !errors.Is(err, errs.ErrUnauthorized) {
			t.Errorf("a guest's %s: %v", name, err)
		}
	}
	if now, err := svc.Themes(admin(t)); err != nil || !reflect.DeepEqual(now, had) {
		t.Errorf("after the refusals: %+v, %v; want %+v", now, err, had)
	}
}

// Many saves at once: each reads what the one before it stored, so none is lost, and the 21st is refused.
func TestThemesAtOnce(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	var wg sync.WaitGroup
	results := make([]error, theme.MaxOwn+3)
	for i := range results {
		wg.Go(func() { _, results[i] = svc.CreateTheme(admin(t), fmt.Sprintf("Theme %d", i), sunset) })
	}
	wg.Wait()
	refused := 0
	for i, err := range results {
		var invalid *errs.ValidationError
		switch {
		case err == nil:
		case errors.As(err, &invalid) && slices.Equal(invalid.Fields, []errs.FieldError{{Path: "", Rule: "maxItems"}}):
			refused++
		default:
			t.Errorf("save %d: %v", i, err)
		}
	}
	if got, err := svc.Themes(admin(t)); err != nil || len(got.Own) != theme.MaxOwn || refused != 3 {
		t.Errorf("%d themes, %d refused, %v; want %d and 3", len(got.Own), refused, err, theme.MaxOwn)
	}
}

// A damaged setting is an error that doesn't quote it, and a save doesn't write over it.
func TestThemesDamaged(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	const damaged = `{"active":"","own":[{"id":"secret"}]}`
	if err := store.SetSetting(t.Context(), persistence.SettingThemes, json.RawMessage(damaged)); err != nil {
		t.Fatal(err)
	}
	_, readErr := svc.Themes(admin(t))
	_, saveErr := svc.CreateTheme(admin(t), "Sunset", sunset)
	for _, err := range []error{readErr, saveErr} {
		if err == nil || errors.Is(err, errs.ErrNotFound) || strings.Contains(err.Error(), "secret") {
			t.Errorf("a damaged setting: %v", err)
		}
	}
	if raw, err := store.Setting(t.Context(), persistence.SettingThemes); err != nil || string(raw) != damaged {
		t.Errorf("stored now: %s, %v", raw, err)
	}
}
