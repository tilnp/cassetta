package golden_test

import (
	"encoding/json"
	"testing"

	"github.com/tilnp/cassetta/internal/testutil/golden"
)

func TestEscape(t *testing.T) {
	cases := map[string]string{
		"plain - text":          "plain - text",
		"a\u2060b":              `a\u2060b`,
		"G\u2010Eazy":           `G\u2010Eazy`,
		"Song \u2013 Live":      `Song \u2013 Live`,
		"Rag\u2019n\u2019Bone":  `Rag\u2019n\u2019Bone`,
		"\u201CA\u201D \u2033":  `\u201CA\u201D \u2033`,
		"x\uFF0Dy":              `x\uFF0Dy`,
		"1 \u2212 2":            `1 \u2212 2`, // MINUS SIGN (Sm), a dash to the fold (keys/fold.go)
		"a\u201Ab":              `a\u201Ab`,   // SINGLE LOW-9 QUOTATION MARK (Ps): looks like ","
		"Song\U000E0001":        `Song\uDB40\uDC01`,
		"Bjo\u0308rk":           `Bjo\u0308rk`, // a combining mark (Mn): decomposed looks like composed
		"1\u20dd":               `1\u20DD`,     // an enclosing mark (Me)
		"Björk, 東京, 🦋, Σίσυφος": "Björk, 東京, 🦋, Σίσυφος",
	}
	for in, want := range cases {
		got := golden.Escape(in)
		if got != want {
			t.Errorf("Escape(%q) = %q, want %q", in, got, want)
		}
		var back string
		if err := json.Unmarshal([]byte(`"`+got+`"`), &back); err != nil || back != in {
			t.Errorf("JSON of Escape(%q) decodes to %q, %v", in, back, err)
		}
	}
}
