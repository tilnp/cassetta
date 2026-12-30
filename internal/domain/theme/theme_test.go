package theme_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/theme"
)

var good = theme.Colors{Background: "#101010", Surface: "#202020", Border: "#303030", Text: "#f0f0f0", MutedText: "#b0b0b0", Accent: "#80c0ff"}

func TestNameRule(t *testing.T) {
	for _, c := range []struct{ name, in, rule string }{
		{"plain", "Sunset", ""},
		{"inner spaces and punctuation", "Late night, no. 2 (blue)", ""},
		{"40 characters of several bytes", strings.Repeat("\U0001F600", 40), ""},
		{"empty", "", "minLength"},
		{"41 characters", strings.Repeat("\u017e", 41), "maxLength"},
		{"a space before", " Sunset", "pattern"},
		{"a no-break space after", "Sunset\u00a0", "pattern"},
		{"only a space", " ", "pattern"},
		{"a line break", "Sun\nset", "pattern"},
		{"a line separator", "Sun\u2028set", "pattern"},
		{"a right-to-left override", "Sun\u202eset", "pattern"},
		{"a zero width space", "Sun\u200bset", "pattern"},
		{"a NUL", "Sun\x00set", "pattern"},
		{"invalid UTF-8", "Sun\xffset", "pattern"},
	} {
		if got := theme.NameRule(c.in); got != c.rule {
			t.Errorf("%s: rule %q, want %q", c.name, got, c.rule)
		}
	}
}

// The same table as in web/src/theme/colors.test.ts: the browser and the server must agree on what is refused.
func TestContrast(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want float64
	}{
		{"#000000", "#ffffff", 21},
		{"#ffffff", "#ffffff", 1},
		{"#777777", "#ffffff", 4.478},
		{"#949494", "#ffffff", 3.033},
		{"#959595", "#ffffff", 2.995},
		{"#5fa8ff", "#111a2b", 7.0715},
		{"#ff0000", "#0000ff", 2.149},
	} {
		for _, got := range []float64{theme.Contrast(c.a, c.b), theme.Contrast(c.b, c.a)} {
			if math.Abs(got-c.want) > 0.005 {
				t.Errorf("%s and %s: %.4f, want %.4f", c.a, c.b, got, c.want)
			}
		}
	}
}

func TestBrokenColors(t *testing.T) {
	with := func(change func(*theme.Colors)) theme.Colors { c := good; change(&c); return c }
	for _, c := range []struct {
		name string
		in   theme.Colors
		want []theme.Broken
	}{
		{"none", good, nil},
		{"no colors", theme.Colors{}, []theme.Broken{
			{"background", "pattern"}, {"surface", "pattern"}, {"border", "pattern"}, {"text", "pattern"}, {"mutedText", "pattern"}, {"accent", "pattern"},
		}},
		{"other ways to write one", with(func(c *theme.Colors) { c.Background, c.Surface, c.Border = "red", "#fff", "#FFFFFF" }), []theme.Broken{
			{"background", "pattern"}, {"surface", "pattern"}, {"border", "pattern"},
		}},
		{"CSS, and more after a color", with(func(c *theme.Colors) { c.Text, c.Accent = "url(https://example.com)", "#80c0ff\n" }), []theme.Broken{
			{"text", "pattern"}, {"accent", "pattern"},
		}},
		{"texts that can't be read on the background", with(func(c *theme.Colors) { c.Text, c.MutedText = "#101010", "#444444" }), []theme.Broken{
			{"text", "contrast"}, {"mutedText", "contrast"},
		}},
		{"an accent that can't be read on the surface only", with(func(c *theme.Colors) { c.Surface = "#80c0ff"; c.Text, c.MutedText = "#909090", "#909090" }), []theme.Broken{
			{"text", "contrast"}, {"mutedText", "contrast"}, {"accent", "contrast"},
		}},
		{"a border that can't be seen is allowed", with(func(c *theme.Colors) { c.Border = c.Surface }), nil},
	} {
		if got := c.in.Broken(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Just at the limit: 3.03 : 1 is stored, 2.995 : 1 isn't.
	white := theme.Colors{Background: "#ffffff", Surface: "#ffffff", Border: "#ffffff", Text: "#949494", MutedText: "#949494", Accent: "#949494"}
	if got := white.Broken(); got != nil {
		t.Errorf("3.03 : 1: %v", got)
	}
	white.Accent = "#959595"
	if got := white.Broken(); !slices.Equal(got, []theme.Broken{{"accent", "contrast"}}) {
		t.Errorf("2.995 : 1: %v", got)
	}
}

// The web app lists the same built-in themes: it alone knows their names and colors.
func TestBuiltInAsInTheWebApp(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/theme/builtin.ts")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^\s+id: "([^"]+)",$`).FindAllStringSubmatch(string(src), -1) {
		ids = append(ids, m[1])
	}
	if !slices.Equal(ids, theme.BuiltIn()) {
		t.Errorf("the web app has %q, the server %q", ids, theme.BuiltIn())
	}
}

func TestParse(t *testing.T) {
	colors, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	own := func(id string) string { return fmt.Sprintf(`{"id":%q,"name":"Sunset","colors":%s}`, id, colors) }
	const id = "00112233aabbccdd"
	many := make([]string, theme.MaxOwn)
	for i := range many {
		many[i] = own(fmt.Sprintf("%016x", i))
	}
	for name, c := range map[string]struct {
		in   string
		want string // the chosen theme
		n    int
	}{
		"none":                        {`{"active":"","own":[]}`, "", 0},
		"automatic":                   {`{"active":"automatic","own":[]}`, "automatic", 0},
		"a built-in one":              {`{"active":"moss","own":[` + own(id) + `]}`, "moss", 1},
		"an own one":                  {`{"own":[` + own(id) + `],"active":"` + id + `"}`, id, 1},
		"one of a later version":      {`{"active":"plaid","own":[` + own(id) + `]}`, "", 1},
		"an own one that isn't there": {`{"active":"` + id + `","own":[]}`, "", 0},
		"as many as there may be":     {`{"active":"","own":[` + strings.Join(many, ",") + `]}`, "", theme.MaxOwn},
	} {
		got, err := theme.Parse(json.RawMessage(c.in))
		if err != nil || got.Active != c.want || len(got.Own) != c.n || got.Own == nil {
			t.Errorf("%s: %+v, %v", name, got, err)
			continue
		}
		again, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := theme.Parse(again); err != nil || !reflect.DeepEqual(back, got) {
			t.Errorf("%s: stored and read again: %+v, %v", name, back, err)
		}
	}
	for name, in := range map[string]string{
		"nothing":               ``,
		"null":                  `null`,
		"no own ones":           `{"active":""}`,
		"no chosen one":         `{"own":[]}`,
		"null members":          `{"active":null,"own":null}`,
		"another member":        `{"active":"","own":[],"css":""}`,
		"too many":              `{"active":"","own":[` + strings.Join(append(many, own(id)), ",") + `]}`,
		"an id twice":           `{"active":"","own":[` + own(id) + `,` + own(id) + `]}`,
		"an id of another form": `{"active":"","own":[` + own("moss") + `]}`,
		"no name":               `{"active":"","own":[{"id":"` + id + `","colors":` + string(colors) + `}]}`,
		"no colors":             `{"active":"","own":[{"id":"` + id + `","name":"Sunset"}]}`,
		"another color":         `{"active":"","own":[` + strings.Replace(own(id), `"accent"`, `"danger":"#ff0000","accent"`, 1) + `]}`,
		"a color in words":      `{"active":"","own":[` + strings.Replace(own(id), "#80c0ff", "red", 1) + `]}`,
		"unreadable":            `{"active":"","own":[` + strings.Replace(own(id), "#f0f0f0", "#111111", 1) + `]}`,
	} {
		if got, err := theme.Parse(json.RawMessage(in)); err == nil {
			t.Errorf("%s: taken as %+v", name, got)
		} else if strings.Contains(err.Error(), "red") || strings.Contains(err.Error(), "Sunset") {
			t.Errorf("%s: the error quotes what was read: %v", name, err)
		}
	}
}
