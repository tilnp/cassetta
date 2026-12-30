// Package theme holds the rules for the admin's themes (ADR-0035): the names and colors a theme of one's own may have, and which themes are built in.
// How a page is drawn with them is the web app's (web/src/theme), which applies the same rules to a guest's themes.
package theme

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// Automatic is the default colors, light or dark as the system is.
const Automatic = "automatic"

const (
	// MaxOwn is the most themes of one's own.
	MaxOwn = 20
	// MaxNameChars is the longest name, in characters.
	MaxNameChars = 40
	// MinContrast is the least contrast of a text color on the background and on the surface: with less, the page can't be read.
	MinContrast = 3
)

// builtIn are the ids of web/src/theme/builtin.ts.
var builtIn = []string{
	"default-light", "default-dark", "midnight", "violet", "moss", "rose", "graphite", "sand", "mint", "high-contrast-light", "high-contrast-dark",
}

// BuiltIn are the ids of the built-in themes, in the order they are listed.
func BuiltIn() []string { return slices.Clone(builtIn) }

// Colors are a theme's six colors, each as #rrggbb in lower case.
type Colors struct {
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Border     string `json:"border"`
	Text       string `json:"text"`
	MutedText  string `json:"mutedText"`
	Accent     string `json:"accent"`
}

// Own is a theme of the admin's own.
type Own struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Colors Colors `json:"colors"`
}

// Themes are the admin's own themes, oldest first, and the chosen one: Automatic, a built-in theme's id or an own one's, or "" until the admin has chosen
// one. Stored as the setting themes.
type Themes struct {
	Active string `json:"active"`
	Own    []Own  `json:"own"`
}

// Has reports whether id can be chosen.
func (t Themes) Has(id string) bool {
	return id == Automatic || slices.Contains(builtIn, id) || t.Index(id) >= 0
}

// Index is the place of an own theme, -1 when there is none with that id.
func (t Themes) Index(id string) int {
	return slices.IndexFunc(t.Own, func(o Own) bool { return o.ID == id })
}

// NameRule names the rule a theme's name breaks, as a validation rule for the API, or "" when it is valid: "minLength", "maxLength", or "pattern" (invalid
// UTF-8, white space at either end, a control or format character, a line or paragraph separator).
func NameRule(s string) string {
	switch {
	case s == "":
		return "minLength"
	case !utf8.ValidString(s):
		return "pattern"
	case utf8.RuneCountInString(s) > MaxNameChars:
		return "maxLength"
	}
	first, _ := utf8.DecodeRuneInString(s)
	last, _ := utf8.DecodeLastRuneInString(s)
	if unicode.IsSpace(first) || unicode.IsSpace(last) {
		return "pattern"
	}
	for _, r := range s {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return "pattern"
		}
	}
	return ""
}

// Broken is a color that breaks a rule: its name in JSON and "pattern" (not #rrggbb) or "contrast" (a text that can't be read).
type Broken struct{ Color, Rule string }

var hex = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Broken are the colors that break a rule, in the order of the fields; none when the theme can be stored. The contrast counts once all are colors.
func (c Colors) Broken() []Broken {
	var out []Broken
	for _, f := range []struct{ name, value string }{
		{"background", c.Background}, {"surface", c.Surface}, {"border", c.Border}, {"text", c.Text}, {"mutedText", c.MutedText}, {"accent", c.Accent},
	} {
		if !hex.MatchString(f.value) {
			out = append(out, Broken{Color: f.name, Rule: "pattern"})
		}
	}
	if out != nil {
		return out
	}
	for _, f := range []struct{ name, value string }{{"text", c.Text}, {"mutedText", c.MutedText}, {"accent", c.Accent}} {
		if min(Contrast(f.value, c.Background), Contrast(f.value, c.Surface)) < MinContrast {
			out = append(out, Broken{Color: f.name, Rule: "contrast"})
		}
	}
	return out
}

// Contrast is the contrast ratio of two colors as WCAG 2.2 defines it, from 1 to 21. Both are #rrggbb.
func Contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(color string) float64 {
	channel := func(i int) float64 {
		n, err := strconv.ParseUint(color[i:i+2], 16, 8)
		if err != nil {
			return 0 // never reached: Broken lets only #rrggbb through
		}
		c := float64(n) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(1) + 0.7152*channel(3) + 0.0722*channel(5)
}

var ownID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// errThemes never quotes what was read.
var errThemes = errors.New("theme: not the admin's themes")

// Parse reads stored or restored Themes: exactly their members, and only what the settings API would store. One exception: a chosen theme that there is
// none of is "", none chosen, since a later version may have more built-in ones (ADR-0019).
func Parse(raw json.RawMessage) (Themes, error) {
	var v struct {
		Active *string `json:"active"`
		Own    *[]struct {
			ID     string  `json:"id"`
			Name   string  `json:"name"`
			Colors *Colors `json:"colors"`
		} `json:"own"`
	}
	if err := jsonv2.Unmarshal(raw, &v, jsonv2.RejectUnknownMembers(true)); err != nil || v.Active == nil || v.Own == nil || len(*v.Own) > MaxOwn {
		return Themes{}, errThemes
	}
	out := Themes{Own: make([]Own, 0, len(*v.Own))}
	for _, o := range *v.Own {
		if !ownID.MatchString(o.ID) || out.Index(o.ID) >= 0 || NameRule(o.Name) != "" || o.Colors == nil || o.Colors.Broken() != nil {
			return Themes{}, errThemes
		}
		out.Own = append(out.Own, Own{ID: o.ID, Name: o.Name, Colors: *o.Colors})
	}
	if out.Has(*v.Active) {
		out.Active = *v.Active
	}
	return out, nil
}
