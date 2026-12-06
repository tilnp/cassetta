package sqlite_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestQueryFilesAreASCII: sqlc v1.31 slices a query out of its file by offsets that a multi-byte character before
// it shifts, so the generated SQL is cut in the wrong place (it happened with an ellipsis in a comment).
func TestQueryFilesAreASCII(t *testing.T) {
	files, err := filepath.Glob("queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no query files: %v", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // a file of this package
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range b {
			if c > 0x7f {
				t.Errorf("%s: byte %d is not ASCII", f, i)
				break
			}
		}
	}
}
