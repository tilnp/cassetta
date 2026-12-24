package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNoticesAreCurrent: the committed file is what the generator writes now, so nothing is shipped without its notice
// (ADR-0031). It fails after a dependency was added, updated or removed, until `make notices` has run, and with the
// generator's own error for a license that isn't allowed.
func TestNoticesAreCurrent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	want, err := generate(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, fileName))
	if err != nil {
		t.Fatalf("%v: run make notices", err)
	}
	if string(got) != want {
		t.Errorf("%s is stale: run make notices and commit the result", fileName)
	}
}

func TestRender(t *testing.T) {
	got := render(
		[]component{{"example.org/a", "v1.0.0", []string{"Apache-2.0", "MIT"}, []text{{"LICENSE", "\nA's license.\r\nLine 2.\n\n"}, {"NOTICE", "A's notice."}}}},
		[]component{{"b", "2.0.0", []string{"ISC"}, []text{{"LICENSE", "B's license."}}}},
	)
	want := head + `
In the server binary:

- example.org/a v1.0.0 (Apache-2.0, MIT)

In the web app:

- b 2.0.0 (ISC)

` + rule + `example.org/a v1.0.0: LICENSE
` + rule + `
A's license.
Line 2.

` + rule + `example.org/a v1.0.0: NOTICE
` + rule + `
A's notice.

` + rule + `b 2.0.0: LICENSE
` + rule + `
B's license.
`
	if got != want {
		t.Errorf("render =\n%s\nwant\n%s", got, want)
	}
}
