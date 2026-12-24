package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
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
		"BSD without military use": readLicense(t, "BSD-3-Clause") +
			"\nThis software is not designed, licensed or intended for use in any military facility.",
		"a condition after MIT":    mit + "\nThe Software must not be used on Mondays.",
		"a condition before MIT":   "Use on Mondays is prohibited.\n" + mit,
		"a condition after Apache": readLicense(t, "Apache-2.0") + "\nYou may not use it on Mondays.",
		"a condition inside Apache": strings.Replace(readLicense(t, "Apache-2.0"), "3. Grant of Patent",
			"You give the author a cake for every copy that you make.\n\n3. Grant of Patent", 1),
		"a condition at Apache's end": strings.Replace(readLicense(t, "Apache-2.0"), "END OF TERMS",
			"10. You must give the author a cake.\n\nEND OF TERMS", 1),
		"MIT and zlib": mit + "\nThe origin of this software must not be misrepresented; you must not claim that you wrote it.",
		"Apache-1.1": strings.Replace(readLicense(t, "BSD-2-Clause"), "THIS SOFTWARE IS PROVIDED", "3. The end-user documentation"+
			" included with the redistribution must include an acknowledgment. 4. The names must not be used to endorse or promote"+
			" products.\n\nTHIS SOFTWARE IS PROVIDED", 1),
		"MIT, a part LGPL":      mit + "\nThe files in third_party/foo are licensed under the LGPL-2.1.",
		"MIT, a part GPLv2":     mit + "\nvendor/x.c is GPLv2, see COPYING.",
		"MIT, a part MPL":       mit + "\nlib/y is under MPL-2.0.",
		"MIT, documents CC-BY":  mit + "\nDocumentation is licensed CC-BY-SA-4.0.",
		"MIT, fonts OFL":        mit + "\nFonts are under the SIL Open Font License 1.1.",
		"MIT for some uses":     mit + "\nFree for non-commercial use. For commercial use buy a license.",
		"BSD with a grant back": readLicense(t, "BSD-3-Clause") + "\nIf you make your Enhancements available, then you hereby grant the author a license to them.",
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

// TestClassifyOtherWordings: wordings of allowed licenses that are common and ask for nothing else.
func TestClassifyOtherWordings(t *testing.T) {
	mit, isc, bsd := readLicense(t, "MIT"), readLicense(t, "ISC"), readLicense(t, "BSD-3-Clause")
	for name, tc := range map[string]struct{ text, want string }{
		"ISC with and":    {strings.Replace(isc, "and/or distribute", "and distribute", 1), "ISC"},
		"MIT, one quote":  {strings.ReplaceAll(mit, `"`, "'"), "MIT"},
		"MIT, curly":      {strings.ReplaceAll(mit, `"`, "\u201c"), "MIT"},
		"MIT, paragraph":  {strings.Replace(mit, "this permission notice", "this permission notice (including the next paragraph)", 1), "MIT"},
		"BSD, no the":     {strings.Replace(bsd, "Neither the name of the", "Neither name of", 1), "BSD-3-Clause"},
		"BSD, this is":    {strings.Replace(readLicense(t, "BSD-2-Clause"), "THIS SOFTWARE IS PROVIDED", "THIS IS PROVIDED", 1), "BSD-2-Clause"},
		"BSD, the author": {bsdAuthor.ReplaceAllString(bsd, "The name of the author may not be used"), "BSD-3-Clause"},
	} {
		if got, err := classify(tc.text); err != nil || !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: classify = %v, %v; want [%s]", name, got, err, tc.want)
		}
	}
}

var bsdAuthor = regexp.MustCompile(`(?s)Neither the name.*?may\s+be\s+used`)
