package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func readLicense(t *testing.T, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", id+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestClassifyAllowsTheOwnersList: every license of ADR-0031's list is recognised by its canonical text (testdata, from
// the SPDX list), also inside comment marks and with other line breaks, and as nothing else.
func TestClassifyAllowsTheOwnersList(t *testing.T) {
	files := map[string]string{ // id → its file, where they differ
		"SQLite public domain": "SQLite-public-domain",
	}
	want := []string{
		"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "ISC", "0BSD", "CC0-1.0", "Unlicense", "BlueOak-1.0.0",
		"SQLite public domain",
	}
	var ids []string
	for _, l := range allowed {
		ids = append(ids, l.id)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("allowed = %v, want ADR-0031's list %v", ids, want)
	}
	for _, id := range want {
		t.Run(id, func(t *testing.T) {
			file := files[id]
			if file == "" {
				file = id
			}
			text := readLicense(t, file)
			for name, text := range map[string]string{
				"as it is":     text,
				"in a comment": "/*\n * " + strings.ReplaceAll(text, "\n", "\n * ") + "\n */",
				"CRLF":         strings.ReplaceAll(text, "\n", "\r\n"),
				"one line":     strings.ReplaceAll(text, "\n", " "),
			} {
				got, err := classify(text)
				if err != nil || !slices.Equal(got, []string{id}) {
					t.Errorf("%s: classify = %v, %v; want [%s]", name, got, err, id)
				}
			}
		})
	}
}

func TestClassifyRefuses(t *testing.T) {
	mit := readLicense(t, "MIT")
	for name, text := range map[string]string{
		"GPL-3.0":                readLicense(t, "GPL-3.0"),
		"MPL-2.0":                readLicense(t, "MPL-2.0"),
		"CC-BY-4.0":              readLicense(t, "CC-BY-4.0"),
		"BSD-4-Clause":           readLicense(t, "BSD-4-Clause"),
		"MIT-0, not on the list": readLicense(t, "MIT-0"),
		"MIT and GPL":            mit + "\n" + readLicense(t, "GPL-3.0"),
		"MIT with an added condition": mit + "\n\"Commons Clause\" License Condition v1.0\n" +
			"The Software is provided to you by the Licensor under the License, as defined below.",
		"the JSON License": strings.Replace(mit, "THE SOFTWARE IS PROVIDED",
			"The Software shall be used for Good, not Evil.\n\nTHE SOFTWARE IS PROVIDED", 1),
		"MIT with a condition inside": strings.Replace(mit, "THE SOFTWARE IS PROVIDED",
			"The Software must not be used on Mondays.\n\nTHE SOFTWARE IS PROVIDED", 1),
		"MIT with fewer rights": strings.Replace(mit, "sublicense, and/or sell", "and/or sublicense", 1),
		"ISC with a condition inside": strings.Replace(readLicense(t, "ISC"), "THE SOFTWARE IS PROVIDED",
			"Use on Mondays needs a fee.\n\nTHE SOFTWARE IS PROVIDED", 1),
		"BSD without nuclear use": readLicense(t, "BSD-3-Clause") +
			"\nThis software is not designed, licensed or intended for use in a nuclear facility.",
		"a name without a text": "MIT",
		"another text":          "All rights reserved.",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := classify(text); err == nil {
				t.Errorf("classify = %v, want an error", got)
			}
		})
	}
	for _, empty := range []string{"", " \n\t", "/*\n */"} {
		if _, err := classify(empty); !errors.Is(err, errNoText) {
			t.Errorf("classify(%q) = %v, want errNoText", empty, err)
		}
	}
}

func TestClassifySeveralLicensesInOneFile(t *testing.T) {
	got, err := classify(readLicense(t, "MIT") + "\n" + readLicense(t, "Apache-2.0"))
	if err != nil || !slices.Equal(got, []string{"Apache-2.0", "MIT"}) {
		t.Errorf("classify = %v, %v; want [Apache-2.0 MIT]", got, err)
	}
}

func TestCheckTerms(t *testing.T) {
	if err := checkTerms("This product includes software developed by Example."); err != nil {
		t.Errorf("a plain notice: %v", err)
	}
	if checkTerms("Parts are under the GNU Lesser\n General Public License.") == nil {
		t.Error("a notice that names the LGPL passes")
	}
}
