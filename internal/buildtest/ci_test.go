package buildtest

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// splitChecks are the required checks of main that ci.yml runs in parts, and the command each stands for (ADR-0032). The rules
// of main go by a job's name, so each has a job with exactly this name, the final one, which waits for the parts.
var splitChecks = map[string]string{
	"make check":        "check",
	"make e2e-browsers": "e2e-browsers",
}

const (
	dockerCheck = "make docker-test" // the third required check, in one job
	partResults = "${{ join(needs.*.result, ' ') }}"
	partsPassed = `[[ "$RESULTS" =~ ^success( success)*$ ]]`
)

var (
	makeStep = regexp.MustCompile(`^make( [a-z][a-z0-9-]*| SHARD=[0-9]+/[0-9]+)+$`)
	shardArg = regexp.MustCompile(` --shard=([0-9]+)/([0-9]+)\b`)
)

// ciProblems lists what keeps a pull request's checks from being all that their commands run. commands gives what make would
// run with the arguments.
func ciProblems(w workflow, commands func(args ...string) ([]string, error)) []string {
	var out []string
	problem := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	// An environment can change what every command runs, without a trace in the command: MAKEFLAGS=-n runs nothing and passes.
	if w.Env != nil {
		problem("the workflow has an environment")
	}
	byName, known := map[string]string{}, map[string]bool{}
	filling, artifacts := 0, map[any]bool{}
	for _, id := range slices.Sorted(maps.Keys(w.Jobs)) {
		job := w.Jobs[id]
		if byName[job.Name] != "" || job.Name == "" {
			problem("%s: the name %q is missing or taken: a required check goes by it", id, job.Name)
		}
		byName[job.Name] = id
		if job.Env != nil {
			problem("%s: an environment, which may change what it runs", id)
		}
		for _, s := range job.Steps {
			if strings.Contains(s.Run, "GITHUB_ENV") || strings.Contains(s.Run, "GITHUB_PATH") {
				problem("%s: a step sets the environment of the next ones", id)
			}
			switch action, _, _ := strings.Cut(s.Uses, "@"); action {
			case "actions/setup-go":
				if s.With["cache"] != false {
					filling++
				}
			case "actions/upload-artifact":
				if artifacts[s.With["name"]] {
					problem("%s: the name of its traces is taken", id)
				}
				artifacts[s.With["name"]] = true
			}
		}
	}
	if filling != 1 {
		problem("%d jobs fill the Go cache, want 1: they share one key", filling)
	}

	// part checks a job that runs make, and gives the commands it runs.
	part := func(id, only string) []string {
		job := w.Jobs[id]
		known[id] = true
		if job.If != only {
			problem("%s runs if %q, want %q", id, job.If, only)
		}
		if len(job.needs()) > 0 {
			problem("%s waits for %q", id, job.needs())
		}
		var runs []string
		traces := false
		for _, s := range job.Steps {
			traces = traces || (s.If == "failure()" && strings.HasPrefix(s.Uses, "actions/upload-artifact@") &&
				s.With["path"] == "e2e/test-results" && s.With["retention-days"] == 7)
			if !makeStep.MatchString(s.Run) {
				continue
			}
			if len(s.Env) > 0 {
				problem("%s: %s has an environment of its own, which may change what it runs", id, s.Run)
			}
			c, err := commands(strings.Fields(s.Run)[1:]...)
			if err != nil {
				problem("%s: %s: %v", id, s.Run, err)
			}
			runs = append(runs, c...)
		}
		browser := func(c string) bool {
			return strings.Contains(c, "playwright test") || strings.Contains(c, "docker-test.sh")
		}
		if slices.ContainsFunc(runs, browser) && !traces {
			problem("%s doesn't keep the traces of failed browser tests 7 days", id)
		}
		return runs
	}

	for _, name := range slices.Sorted(maps.Keys(splitChecks)) {
		id, ok := byName[name]
		if !ok {
			problem("no job named %s", name)
			continue
		}
		known[id] = true
		final := w.Jobs[id]
		// Without always(), GitHub skips the job when a part failed, and counts a skipped required check as passed.
		if final.If != "always()" {
			problem("%s runs if %q, want always()", id, final.If)
		}
		if len(final.Steps) != 1 || final.Steps[0].Env["RESULTS"] != partResults ||
			!strings.HasSuffix(strings.TrimSpace(final.Steps[0].Run), "\n"+partsPassed) {
			problem("%s doesn't end with whether every part passed", id)
		}
		if len(final.needs()) == 0 {
			problem("%s waits for no part", id)
		}
		var runs []string
		for _, p := range final.needs() {
			runs = append(runs, part(p, "")...)
		}
		want, err := commands(splitChecks[name])
		if err != nil || len(want) == 0 {
			problem("%s: %d commands, %v", name, len(want), err)
		}
		for _, c := range want {
			if why := notRun(c, runs); why != "" {
				problem("%s: %s: %s", name, why, c)
			}
		}
	}
	if id, ok := byName[dockerCheck]; !ok {
		problem("no job named %s", dockerCheck)
	} else if !slices.ContainsFunc(part(id, "github.base_ref == 'main'"), func(c string) bool { return c == "scripts/docker-test.sh" }) {
		problem("%s doesn't run it", id)
	}
	for _, id := range slices.Sorted(maps.Keys(w.Jobs)) {
		if !known[id] {
			problem("%s is part of no required check", id)
		}
	}
	return out
}

// notRun says why the commands in runs don't cover command: neither the whole of it is there, nor each of its shards.
func notRun(command string, runs []string) string {
	shards := map[int][]int{} // the parts there are, by their number
	for _, r := range runs {
		m := shardArg.FindStringSubmatch(r)
		if m == nil {
			if r == command {
				return ""
			}
			continue
		}
		if strings.Replace(r, m[0], "", 1) != command {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		total, _ := strconv.Atoi(m[2])
		shards[total] = append(shards[total], n)
	}
	if len(shards) == 0 {
		return "in no job"
	}
	var missing []string
	for _, total := range slices.Sorted(maps.Keys(shards)) {
		before := len(missing)
		for n := 1; n <= total; n++ {
			if !slices.Contains(shards[total], n) {
				missing = append(missing, fmt.Sprintf("%d/%d", n, total))
			}
		}
		if total > 0 && len(missing) == before {
			return ""
		}
	}
	return "no shard " + strings.Join(missing, ", ")
}

// makeCommands gives what make would run (-n) with the arguments, one command per line, without make check's last words.
func makeCommands(t *testing.T) func(args ...string) ([]string, error) {
	t.Helper()
	web := webFixture(t) // one for all, since its path is in the commands
	return func(args ...string) ([]string, error) {
		out, code := makeIn(t, web, append([]string{"-n"}, args...)...)
		if code != 0 {
			return nil, fmt.Errorf("make -n exits %d: %s", code, out)
		}
		var commands []string
		for line := range strings.Lines(strings.ReplaceAll(out, "\\\n", " ")) {
			if line = strings.TrimSpace(line); line != "" && line != `echo "make check: all green"` {
				commands = append(commands, line)
			}
		}
		return commands, nil
	}
}

// TestCIRunsEverything: pull requests run every command of make check and make e2e-browsers, in parts that their final jobs wait
// for, and those into main also make docker-test (owner, 2026-12-24 and 29).
func TestCIRunsEverything(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	w := readWorkflow(t, "ci.yml")
	if pr, ok := trigger(w.On); !pr || !ok {
		t.Error("it doesn't run on pull requests")
	}
	commands := makeCommands(t)
	for _, p := range ciProblems(w, commands) {
		t.Error(p)
	}
	for _, c := range [][2]string{{"check", "go test -race"}, {"check", "npx playwright test"}, {"e2e-browsers", "E2E_BROWSER=webkit"}} {
		got, err := commands(c[0])
		if err != nil || !strings.Contains(strings.Join(got, "\n"), c[1]) {
			t.Errorf("make %s: no %q among its commands (%v)", c[0], c[1], err)
		}
	}
}

// TestCIFinalJobs: a final job passes only if every part passed. GitHub's results are success, failure, cancelled and skipped.
func TestCIFinalJobs(t *testing.T) {
	w := readWorkflow(t, "ci.yml")
	found := 0
	for id, job := range w.Jobs {
		if splitChecks[job.Name] == "" {
			continue
		}
		found++
		if len(job.Steps) != 1 {
			t.Fatalf("%s has %d steps, want 1", id, len(job.Steps))
		}
		passes := func(results string) bool {
			// As GitHub runs `shell: bash`.
			cmd := exec.CommandContext(t.Context(), "bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", job.Steps[0].Run) //nolint:gosec // the repository's script
			cmd.Env = append(os.Environ(), "RESULTS="+results)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), results) {
				t.Errorf("%s doesn't show the results %q: %s", id, results, out)
			}
			return err == nil
		}
		parts := len(job.needs())
		all := slices.Repeat([]string{"success"}, parts)
		if !passes(strings.Join(all, " ")) {
			t.Errorf("%s fails although its %d parts passed", id, parts)
		}
		if passes("") {
			t.Errorf("%s passes without a result", id)
		}
		for i := range parts {
			for _, result := range []string{"failure", "cancelled", "skipped", ""} {
				results := slices.Clone(all)
				results[i] = result
				if passes(strings.Join(results, " ")) {
					t.Errorf("%s passes with %q", id, results)
				}
			}
		}
	}
	if found != len(splitChecks) {
		t.Errorf("%d final jobs, want %d", found, len(splitChecks))
	}
}

const goodParts = `jobs:
  go:
    name: make check-go
    steps:
      - uses: actions/setup-go@x
      - run: make check-go
  web:
    name: make check-web
    steps:
      - uses: actions/setup-go@x
        with: {cache: false}
      - run: make check-web
      - uses: actions/upload-artifact@x
        if: failure()
        with: {name: web, path: e2e/test-results, retention-days: 7}
  check:
    name: make check
    needs: [go, web]
    if: always()
    steps:
      - env: {RESULTS: "${{ join(needs.*.result, ' ') }}"}
        run: |
          echo "$RESULTS"
          [[ "$RESULTS" =~ ^success( success)*$ ]]
  webkit-1:
    name: make e2e-webkit 1/2
    steps:
      - run: make e2e-webkit SHARD=1/2
      - uses: actions/upload-artifact@x
        if: failure()
        with: {name: webkit-1, path: e2e/test-results, retention-days: 7}
  webkit-2:
    name: make e2e-webkit 2/2
    steps:
      - run: make e2e-webkit SHARD=2/2
      - uses: actions/upload-artifact@x
        if: failure()
        with: {name: webkit-2, path: e2e/test-results, retention-days: 7}
  browsers:
    name: make e2e-browsers
    needs: [webkit-1, webkit-2]
    if: always()
    steps:
      - env: {RESULTS: "${{ join(needs.*.result, ' ') }}"}
        run: |
          echo "$RESULTS"
          [[ "$RESULTS" =~ ^success( success)*$ ]]
  docker:
    name: make docker-test
    if: github.base_ref == 'main'
    steps:
      - run: make docker-test
      - uses: actions/upload-artifact@x
        if: failure()
        with: {name: docker, path: e2e/test-results, retention-days: 7}
`

// TestCIProblems: each rule refuses an example that breaks it. old is replaced by new in a good workflow.
func TestCIProblems(t *testing.T) {
	commands := func(args ...string) ([]string, error) {
		switch strings.Join(args, " ") {
		case "check":
			return []string{"lint", "go test", "playwright test"}, nil
		case "check-go":
			return []string{"lint", "go test"}, nil
		case "check-web":
			return []string{"playwright test"}, nil
		case "e2e-browsers", "e2e-webkit":
			return []string{"install webkit", "WEBKIT playwright test"}, nil
		case "e2e-webkit SHARD=1/2", "e2e-webkit SHARD=2/2", "e2e-webkit SHARD=1/3", "e2e-webkit SHARD=2/3":
			return []string{"install webkit", "WEBKIT playwright test --shard=" + strings.TrimPrefix(args[1], "SHARD=")}, nil
		case "docker-test":
			return []string{"scripts/docker-test.sh"}, nil
		}
		return nil, errors.New("no rule to make it")
	}
	problems := func(data string) string {
		var w workflow
		if err := yaml.Unmarshal([]byte(data), &w); err != nil {
			t.Fatal(err)
		}
		return strings.Join(ciProblems(w, commands), "; ")
	}
	if got := problems(goodParts); got != "" {
		t.Errorf("the good workflow has problems: %s", got)
	}
	const results = `      - env: {RESULTS: "${{ join(needs.*.result, ' ') }}"}`
	for name, c := range map[string]struct{ old, new, want string }{
		"a part that isn't waited for":    {"needs: [go, web]", "needs: [web]", "make check: in no job: go test"},
		"no part":                         {"    needs: [go, web]\n", "", "check waits for no part"},
		"a command left out":              {"run: make check-go", "run: echo", "in no job: lint"},
		"a failure hidden":                {"run: make check-go", "run: make check-go || true", "in no job: lint"},
		"a target that is gone":           {"run: make check-go", "run: make go-check", "no rule to make it"},
		"a variable by environment":       {"run: make check-go", "run: make check-go\n        env: {MAKEFLAGS: -n}", "an environment of its own"},
		"a job's environment":             {"    name: make check-go\n", "    name: make check-go\n    env: {MAKEFLAGS: -n}\n", "go: an environment"},
		"the workflow's environment":      {"jobs:\n", "env: {MAKEFLAGS: -n}\njobs:\n", "the workflow has an environment"},
		"a step's for the next ones":      {"      - run: make check-go", "      - run: echo MAKEFLAGS=-n >> \"$GITHUB_ENV\"\n      - run: make check-go", "go: a step sets the environment"},
		"a shard missing":                 {"needs: [webkit-1, webkit-2]", "needs: [webkit-1]", "make e2e-browsers: no shard 2/2: WEBKIT"},
		"a shard twice":                   {"SHARD=2/2", "SHARD=1/2", "no shard 2/2"},
		"shards of different totals":      {"SHARD=2/2", "SHARD=2/3", "no shard 2/2, 1/3, 3/3"},
		"a part only sometimes":           {"    name: make check-go\n", "    name: make check-go\n    if: github.actor != 'x'\n", "go runs if"},
		"a part after another":            {"    name: make check-go\n", "    name: make check-go\n    needs: web\n", "go waits for"},
		"a final job skipped":             {"    if: always()\n", "", `check runs if "", want always()`},
		"a final job after a failure":     {"if: always()", "if: failure()", `check runs if "failure()"`},
		"a final job that doesn't look":   {results, "      - env: {RESULTS: success}", "whether every part passed"},
		"a final job that hides it":       {"success)*$ ]]", "success)*$ ]] || true", "whether every part passed"},
		"a final job with another step":   {results, "      - run: exit 0\n" + results, "whether every part passed"},
		"a final job renamed":             {"name: make check\n", "name: check\n", "no job named make check"},
		"a name twice":                    {"name: make check-go", "name: make check-web", "is missing or taken"},
		"no name":                         {"    name: make check-go\n", "", "is missing or taken"},
		"two jobs fill the Go cache":      {"        with: {cache: false}\n", "", "2 jobs fill the Go cache"},
		"no job fills it":                 {"      - uses: actions/setup-go@x\n      - run", "      - run", "0 jobs fill the Go cache"},
		"no traces":                       {"path: e2e/test-results", "path: x", "web doesn't keep the traces"},
		"traces kept for one name":        {"name: webkit-2, path", "name: webkit-1, path", "the name of its traces is taken"},
		"docker-test for all":             {"    if: github.base_ref == 'main'\n", "", "docker runs if"},
		"no docker-test":                  {"name: make docker-test", "name: docker", "no job named make docker-test"},
		"another command for docker-test": {"run: make docker-test", "run: make check-go", "docker doesn't run it"},
		"a job for nothing":               {"  docker:\n", "  more:\n    name: more\n  docker:\n", "more is part of no required check"},
	} {
		if !strings.Contains(goodParts, c.old) {
			t.Errorf("%s: %q isn't in the good workflow", name, c.old)
			continue
		}
		if got := problems(strings.Replace(goodParts, c.old, c.new, 1)); !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q, want %q", name, got, c.want)
		}
	}
}
