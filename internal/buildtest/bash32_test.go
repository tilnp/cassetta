package buildtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// notBash32 are the constructs the hooks and scripts must not use: they run on bash 3.2, macOS's default, without GNU
// coreutils (owner decision, 2026-12-22). Each has an example it must match. What a pattern can't see (an empty array
// expanded under `set -u`) is covered by `make hooks-bash32`, the hook tests on a real bash 3.2.
var notBash32 = []struct {
	name    string
	re      *regexp.Regexp
	example string
}{
	{"mapfile, readarray, coproc (bash 4)", regexp.MustCompile(`\b(mapfile|readarray|coproc)\b`), "mapfile -d '' a < f"},
	{"associative array, global or nameref (bash 4)", regexp.MustCompile(`\b(declare|local|typeset)\s+-\w*[Agn]`), "declare -A m"},
	{"case conversion (bash 4)", regexp.MustCompile(`\$\{\w+(\[[^]]*\])?[\^,]`), "${x,,}"},
	{"${x@Q} (bash 4.4)", regexp.MustCompile(`\$\{\w+(\[[^]]*\])?@\w\}`), "${x@Q}"},
	{"a negative array index (bash 4.3)", regexp.MustCompile(`\$\{\w+\[-`), "${a[-1]}"},
	{"[[ -v ]] (bash 4.2)", regexp.MustCompile(`\[\[\s+(!\s+)?-v\s`), "[[ -v x ]]"},
	{"wait -n (bash 4.3)", regexp.MustCompile(`\bwait\s+-n\b`), "wait -n"},
	{"&>> or |& (bash 4)", regexp.MustCompile(`&>>|\|&`), "make |& tee log"},
	{";& or ;;& (bash 4)", regexp.MustCompile(`;&`), "a) x ;;&"},
	{"printf %(…)T (bash 4.2)", regexp.MustCompile(`%\([^)]*\)T`), "printf '%(%F)T'"},
	{"BASHPID, EPOCHSECONDS, globstar (bash 4, 5)", regexp.MustCompile(`\b(BASHPID|EPOCHSECONDS|EPOCHREALTIME|globstar)\b`), "$BASHPID"},
	{"timeout (GNU coreutils)", regexp.MustCompile(`(^|[\s;&|(])g?timeout\s+(-|"?[$0-9])`), "timeout 30 docker run x"},
	{"readlink -f, sed -i, date -d, grep -P (GNU)", regexp.MustCompile(`\b(readlink\s+-f|sed\s+-i|date\s+-d|grep\s+-\w*P)`), "grep -qP x"},
}

func TestShellScriptsUseBash32(t *testing.T) {
	for _, c := range notBash32 {
		if !c.re.MatchString(c.example) {
			t.Errorf("%s: the pattern doesn't match its example %q", c.name, c.example)
		}
	}
	files := 0
	for _, dir := range []string{".githooks", "scripts"} {
		entries, err := os.ReadDir(filepath.Join("..", "..", dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join("..", "..", dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			files++
			for i, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "#") {
					continue
				}
				for _, c := range notBash32 {
					if c.re.MatchString(line) {
						t.Errorf("%s/%s:%d: %s: %s", dir, e.Name(), i+1, c.name, strings.TrimSpace(line))
					}
				}
			}
		}
	}
	if files < 5 { // commit-msg, pre-commit, pre-push, docker-test.sh, release.sh
		t.Errorf("%d scripts checked, want at least 5", files)
	}
}
