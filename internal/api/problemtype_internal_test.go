package api

import (
	"os"
	"strings"
	"testing"
)

// Every problem type the api sends is listed in docs/api/problems.md, under its name, with its title and detail.
func TestProblemTypesAreDocumented(t *testing.T) {
	doc, err := os.ReadFile("../../docs/api/problems.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(problemTypes) == 0 {
		t.Fatal("no problem types")
	}
	for name, pt := range problemTypes {
		_, section, ok := strings.Cut(string(doc), "\n## "+string(name)+"\n")
		if !ok {
			t.Errorf("docs/api/problems.md has no section %q", name)
			continue
		}
		section, _, _ = strings.Cut(section, "\n## ")
		for _, want := range []string{"| Title | " + pt.title + " |", "| Detail | " + pt.detail + " |"} {
			if !strings.Contains(section, want) {
				t.Errorf("section %q lacks %q", name, want)
			}
		}
	}
}
