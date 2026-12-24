package buildtest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

// workflow is the part of a GitHub Actions workflow that the rules of ADR-0032 are about.
type workflow struct {
	On          any            `yaml:"on"`
	Permissions any            `yaml:"permissions"`
	Concurrency map[string]any `yaml:"concurrency"`
	Defaults    struct {
		Run struct {
			Shell string `yaml:"shell"`
		} `yaml:"run"`
	} `yaml:"defaults"`
	Jobs map[string]workflowJob `yaml:"jobs"`
}

type workflowJob struct {
	If          string `yaml:"if"`
	Needs       any    `yaml:"needs"`
	RunsOn      any    `yaml:"runs-on"`
	Timeout     int    `yaml:"timeout-minutes"`
	Permissions any    `yaml:"permissions"`
	Strategy    struct {
		Matrix map[string]any `yaml:"matrix"`
	} `yaml:"strategy"`
	Uses            string         `yaml:"uses"`
	Container       any            `yaml:"container"`
	Services        any            `yaml:"services"`
	Defaults        any            `yaml:"defaults"`
	Concurrency     any            `yaml:"concurrency"`
	ContinueOnError any            `yaml:"continue-on-error"`
	Steps           []workflowStep `yaml:"steps"`
}

type workflowStep struct {
	If              string            `yaml:"if"`
	Uses            string            `yaml:"uses"`
	Run             string            `yaml:"run"`
	Shell           string            `yaml:"shell"`
	With            map[string]any    `yaml:"with"`
	Env             map[string]string `yaml:"env"`
	ContinueOnError any               `yaml:"continue-on-error"`
}

var (
	pinnedAction  = regexp.MustCompile(`^actions/(checkout|setup-go|setup-node|upload-artifact)@[0-9a-f]{40}$`)
	versionNoted  = regexp.MustCompile(`(?m)^\s*(?:- )?uses: \S+@[0-9a-f]{40} # v\d+\.\d+\.\d+$`)
	matrixValue   = regexp.MustCompile(`^\$\{\{ matrix\.(\w+) \}\}$`)
	anySecret     = regexp.MustCompile(`(?i)\bsecrets\b`)
	ownToken      = regexp.MustCompile(`(?i)\bsecrets\.GITHUB_TOKEN\b`)
	githubToken   = regexp.MustCompile(`(?i)\bgithub\s*(\.\s*token\b|\[)|\btojson\s*\(\s*github\s*\)`)
	buildkitImage = regexp.MustCompile(`moby/buildkit[^\s"']*`)
	runners       = []string{"ubuntu-24.04", "ubuntu-24.04-arm"}
)

// workflowProblems lists what in a workflow breaks a rule of ADR-0032.
func workflowProblems(data []byte) []string {
	var w workflow
	var all map[string]any
	if err := yaml.Unmarshal(data, &w); err != nil {
		return []string{"not understood: " + err.Error()}
	}
	if err := yaml.Unmarshal(data, &all); err != nil {
		return []string{"not understood: " + err.Error()}
	}
	plain, err := yaml.Marshal(all) // without the comments
	if err != nil {
		return []string{"not understood: " + err.Error()}
	}
	var out []string
	problem := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }

	pullRequest, ok := trigger(w.On)
	if !ok {
		problem("a trigger other than pull_request or a push of v* tags")
	}
	if p, ok := w.Permissions.(map[string]any); !ok || len(p) != 1 || p["contents"] != "read" {
		problem("the workflow's permissions aren't contents: read")
	}
	if w.Defaults.Run.Shell != "bash" {
		problem("the default shell isn't bash, so a failing pipe passes")
	}
	// All workflows share the groups' names, so a pull request must not be able to choose the one of a running release.
	group := "release"
	if pullRequest {
		group = "ci-${{ github.event.pull_request.number }}"
	}
	if got := w.Concurrency["group"]; got != group {
		problem("the concurrency group is %v, want %s", got, group)
	}
	if cancel := w.Concurrency["cancel-in-progress"]; cancel != pullRequest {
		problem("cancel-in-progress is %v, want %v", cancel, pullRequest)
	}
	rest := string(plain)
	if !pullRequest {
		rest = ownToken.ReplaceAllString(rest, "")
	} else if githubToken.MatchString(rest) {
		problem("a pull request's run uses the token")
	}
	if anySecret.MatchString(rest) {
		problem("a secret")
	}
	for _, image := range buildkitImage.FindAllString(string(plain), -1) {
		if !pinnedImage.MatchString(image) {
			problem("BuildKit isn't pinned by digest: %s", image)
		}
	}

	uses := 0
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		job := w.Jobs[name]
		for _, p := range jobProblems(job, pullRequest) {
			problem("%s: %s", name, p)
		}
		for _, s := range job.Steps {
			if s.Uses != "" {
				uses++
			}
		}
	}
	if len(w.Jobs) == 0 {
		problem("no jobs")
	}
	if noted := len(versionNoted.FindAllString(string(data), -1)); noted != uses {
		problem("%d of %d actions have their version in a comment", noted, uses)
	}
	return out
}

// trigger reports whether the workflow runs on pull requests, else on pushed v* tags; not ok if on anything else.
func trigger(on any) (pullRequest, ok bool) {
	if on == "pull_request" {
		return true, true
	}
	events, isMap := on.(map[string]any)
	if !isMap || len(events) != 1 {
		return false, false
	}
	if _, pr := events["pull_request"]; pr {
		return true, true
	}
	push, isMap := events["push"].(map[string]any)
	if !isMap || len(push) != 1 {
		return false, false
	}
	tags, isList := push["tags"].([]any)
	return false, isList && len(tags) == 1 && tags[0] == "v*"
}

func jobProblems(job workflowJob, pullRequest bool) []string {
	var out []string
	problem := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if job.Uses != "" || job.Container != nil || job.Services != nil || job.Defaults != nil {
		problem("a called workflow, a container, a service or defaults of its own")
	}
	if job.ContinueOnError != nil {
		problem("continue-on-error hides a failure")
	}
	if job.Concurrency != nil {
		problem("a concurrency group of its own")
	}
	for key := range job.Strategy.Matrix {
		if key != "runner" {
			problem("a matrix with %s: it could add a runner or leave one out", key)
		}
	}
	if job.Timeout < 1 || job.Timeout > 60 {
		problem("a time limit of %d minutes, want 1 to 60", job.Timeout)
	}
	on := []any{job.RunsOn}
	if m := matrixValue.FindStringSubmatch(fmt.Sprint(job.RunsOn)); m != nil {
		on, _ = job.Strategy.Matrix[m[1]].([]any)
	}
	if len(on) == 0 {
		problem("no runner")
	}
	for _, r := range on {
		if label, _ := r.(string); !slices.Contains(runners, label) {
			problem("the runner %v isn't one of %v", r, runners)
		}
	}
	if job.Permissions != nil {
		scopes, ok := job.Permissions.(map[string]any)
		if !ok {
			problem("permissions %v for everything", job.Permissions)
		}
		writes := 0
		for _, access := range scopes {
			if access != "read" && access != "none" {
				writes++
			}
		}
		if writes > 1 || (writes > 0 && pullRequest) {
			problem("may write to %d scopes", writes)
		}
	}
	for i, s := range job.Steps {
		for _, p := range stepProblems(s, pullRequest) {
			problem("step %d: %s", i+1, p)
		}
	}
	return out
}

func stepProblems(s workflowStep, pullRequest bool) []string {
	var out []string
	if s.ContinueOnError != nil {
		out = append(out, "continue-on-error hides a failure")
	}
	if strings.Contains(s.Run, "${{") {
		out = append(out, "an expression in a script: pass it in env")
	}
	if s.Shell != "" {
		out = append(out, "a shell of its own")
	}
	// A skipped step leaves its job green. Only what happens after a failure may depend on something.
	if s.If != "" && (s.If != "failure()" || !strings.HasPrefix(s.Uses, "actions/upload-artifact@")) {
		out = append(out, "a step with a condition: "+s.If)
	}
	if s.Uses == "" {
		return out
	}
	if !pinnedAction.MatchString(s.Uses) {
		out = append(out, "not an allowed action with its full commit SHA: "+s.Uses)
	}
	off := func(input string) bool { return s.With[input] == false || s.With[input] == "false" }
	switch action, _, _ := strings.Cut(s.Uses, "@"); action {
	case "actions/checkout":
		if !off("persist-credentials") {
			out = append(out, "checkout stores the token: persist-credentials: false")
		}
	case "actions/setup-go":
		if !pullRequest && !off("cache") {
			out = append(out, "a cache in a release")
		}
	case "actions/setup-node":
		if !pullRequest && (s.With["cache"] != nil || !off("package-manager-cache")) {
			out = append(out, "a cache in a release")
		}
	}
	return out
}

// workflowFiles are the repository's workflows by file name.
func workflowFiles(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := filepath.Glob("../../.github/workflows/*")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range files {
		if out[filepath.Base(f)], err = os.ReadFile(f); err != nil { //nolint:gosec // the repository's files
			t.Fatal(err)
		}
	}
	return out
}

// TestWorkflows: every workflow keeps the rules of ADR-0032. An action of the repository's own (.github/actions) would be code
// that these rules don't see.
func TestWorkflows(t *testing.T) {
	for name, data := range workflowFiles(t) {
		for _, p := range workflowProblems(data) {
			t.Errorf("%s: %s", name, p)
		}
	}
	if _, err := os.Stat("../../.github/actions"); err == nil {
		t.Error("there are actions in .github/actions, which no rule checks")
	}
}

const (
	goodCI = `name: CI
on:
  pull_request:
permissions:
  contents: read
concurrency:
  group: ci-${{ github.event.pull_request.number }}
  cancel-in-progress: true
defaults:
  run:
    shell: bash
jobs:
  check:
    runs-on: ubuntu-24.04
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
      - run: make check # no secrets here
        env:
          TITLE: ${{ github.event.pull_request.title }}
`
	goodRelease = `name: Release
on:
  push:
    tags: ["v*"]
permissions:
  contents: read
concurrency:
  group: release
  cancel-in-progress: false
defaults:
  run:
    shell: bash
jobs:
  test:
    strategy:
      matrix:
        runner: [ubuntu-24.04, ubuntu-24.04-arm]
    runs-on: ${{ matrix.runner }}
    timeout-minutes: 30
    permissions:
      contents: read
      packages: write
    steps:
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          cache: false
      - uses: actions/setup-node@8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce # v7.2.0
        with:
          package-manager-cache: false
      - run: docker buildx create --driver-opt "image=moby/buildkit:v1@sha256:0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a"
        env:
          GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
          TOKEN: ${{ github.token }}
`
)

// TestWorkflowProblems: each rule refuses an example that breaks it. old is replaced by new in a good workflow.
func TestWorkflowProblems(t *testing.T) {
	for name, good := range map[string]string{"CI": goodCI, "release": goodRelease} {
		if got := workflowProblems([]byte(good)); len(got) > 0 {
			t.Errorf("the good %s workflow has problems: %q", name, got)
		}
	}
	const sha = "@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1"
	for name, c := range map[string]struct{ good, old, new, want string }{
		"not YAML":                   {goodCI, "name: CI", "name: [", "not understood"},
		"pull_request_target":        {goodCI, "  pull_request:", "  pull_request_target:", "a trigger"},
		"workflow_run":               {goodCI, "  pull_request:", "  workflow_run: {workflows: [x]}", "a trigger"},
		"two triggers":               {goodCI, "  pull_request:", "  pull_request:\n  issue_comment:", "a trigger"},
		"a list of triggers":         {goodCI, "on:\n  pull_request:", "on: [pull_request, push]", "a trigger"},
		"a push to branches":         {goodRelease, `tags: ["v*"]`, `branches: [main]`, "a trigger"},
		"a push of tags or branches": {goodRelease, `tags: ["v*"]`, "tags: [\"v*\"]\n    branches: [main]", "a trigger"},
		"any tag":                    {goodRelease, `["v*"]`, `["*"]`, "a trigger"},
		"no permissions":             {goodCI, "permissions:\n  contents: read\n", "", "permissions aren't"},
		"write-all":                  {goodCI, "permissions:\n  contents: read\n", "permissions: write-all\n", "permissions aren't"},
		"more to read":               {goodCI, "  contents: read\n", "  contents: read\n  packages: read\n", "permissions aren't"},
		"a PR job that writes":       {goodCI, "    timeout-minutes", "    permissions: {pull-requests: write}\n    timeout-minutes", "may write to 1"},
		"a job that writes twice":    {goodRelease, "      contents: read", "      contents: write", "may write to 2"},
		"a job with write-all":       {goodRelease, "    permissions:\n      contents: read\n      packages: write", "    permissions: write-all", "for everything"},
		"no shell":                   {goodCI, "    shell: bash", "    shell: sh", "default shell"},
		"a step's shell":             {goodCI, "      - run: make check", "      - shell: sh\n        run: make check", "a shell of its own"},
		"no concurrency":             {goodCI, "  group: ci-${{ github.event.pull_request.number }}\n", "", "the concurrency group"},
		"old runs go on":             {goodCI, "cancel-in-progress: true", "cancel-in-progress: false", "cancel-in-progress is false"},
		"a release is canceled":      {goodRelease, "cancel-in-progress: false", "cancel-in-progress: true", "cancel-in-progress is true"},
		"a secret in a PR":           {goodCI, "github.event.pull_request.title", "secrets.GITHUB_TOKEN", "a secret"},
		"the token in a PR":          {goodCI, "github.event.pull_request.title", "github.token", "uses the token"},
		"the token by index":         {goodCI, "github.event.pull_request.title", "github['token']", "uses the token"},
		"the whole context":          {goodCI, "github.event.pull_request.title", "toJSON(github)", "uses the token"},
		"another secret":             {goodRelease, "secrets.GITHUB_TOKEN", "secrets.PAT", "a secret"},
		"all secrets":                {goodRelease, "secrets.GITHUB_TOKEN", "toJSON(secrets)", "a secret"},
		"BuildKit by tag":            {goodRelease, ":v1@sha256:0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a0a", ":v1", "BuildKit"},
		"an expression in a script":  {goodCI, "make check #", "echo ${{ github.head_ref }} #", "an expression"},
		"an action by tag":           {goodCI, "actions/checkout" + sha, "actions/checkout@v7", "full commit SHA"},
		"an action by short SHA":     {goodCI, "actions/checkout" + sha, "actions/checkout@3d3c42e # v7.0.1", "full commit SHA"},
		"someone else's action":      {goodCI, "actions/checkout" + sha, "docker/login-action" + sha, "not an allowed action"},
		"another GitHub action":      {goodCI, "actions/checkout" + sha, "actions/github-script" + sha, "not an allowed action"},
		"a local action":             {goodCI, "actions/checkout" + sha, "./.github/actions/x", "not an allowed action"},
		"an image as an action":      {goodCI, "actions/checkout" + sha, "docker://alpine:3", "not an allowed action"},
		"no version in a comment":    {goodCI, " # v7.0.1", "", "1 of 2 actions"},
		"stored credentials":         {goodCI, "persist-credentials: false", "persist-credentials: true", "stores the token"},
		"credentials by default":     {goodCI, "        with:\n          persist-credentials: false\n", "", "stores the token"},
		"a Go cache in a release":    {goodRelease, "        with:\n          cache: false\n", "", "a cache"},
		"an npm cache in a release":  {goodRelease, "package-manager-cache: false", "cache: npm", "a cache"},
		"a self-hosted runner":       {goodCI, "runs-on: ubuntu-24.04", "runs-on: self-hosted", "the runner"},
		"runner labels":              {goodCI, "runs-on: ubuntu-24.04", "runs-on: [self-hosted, linux]", "the runner"},
		"a moving runner":            {goodCI, "runs-on: ubuntu-24.04", "runs-on: ubuntu-latest", "the runner"},
		"a runner in a matrix":       {goodRelease, "[ubuntu-24.04, ubuntu-24.04-arm]", "[ubuntu-24.04, macos-15]", "the runner macos-15"},
		"a runner included":          {goodRelease, "        runner: [", "        include: [{runner: self-hosted}]\n        runner: [", "a matrix with include"},
		"a runner by expression":     {goodCI, "runs-on: ubuntu-24.04", "runs-on: ${{ github.head_ref }}", "the runner"},
		"no time limit":              {goodCI, "    timeout-minutes: 30\n", "", "a time limit of 0"},
		"a long time limit":          {goodCI, "timeout-minutes: 30", "timeout-minutes: 360", "a time limit of 360"},
		"a step that may fail":       {goodCI, "      - run: make check", "      - continue-on-error: true\n        run: make check", "hides a failure"},
		"a job that may fail":        {goodCI, "    timeout-minutes", "    continue-on-error: true\n    timeout-minutes", "hides a failure"},
		"a container":                {goodCI, "    timeout-minutes", "    container: alpine:3\n    timeout-minutes", "a container"},
		"a step only sometimes":      {goodRelease, "      - run: docker", "      - if: matrix.runner == 'ubuntu-24.04'\n        run: docker", "a step with a condition"},
		"a check skipped by a step":  {goodCI, "      - run: make check", "      - if: github.actor != 'dependabot[bot]'\n        run: make check", "a step with a condition"},
		"a runner excluded":          {goodRelease, "        runner: [", "        exclude: [{runner: ubuntu-24.04-arm}]\n        runner: [", "a matrix with exclude"},
		"a branch's group":           {goodCI, "group: ci-${{ github.event.pull_request.number }}", "group: ${{ github.head_ref }}", "the concurrency group"},
		"the release's group":        {goodCI, "group: ci-${{ github.event.pull_request.number }}", "group: release", "the concurrency group"},
		"a release's other group":    {goodRelease, "group: release", "group: ${{ github.ref }}", "the concurrency group"},
		"a job's group":              {goodCI, "    timeout-minutes", "    concurrency: {group: release, cancel-in-progress: true}\n    timeout-minutes", "a concurrency group of its own"},
		"no jobs":                    {"on: pull_request\n", "", "", "no jobs"},
	} {
		if !strings.Contains(c.good, c.old) {
			t.Errorf("%s: %q isn't in the good workflow", name, c.old)
			continue
		}
		got := strings.Join(workflowProblems([]byte(strings.Replace(c.good, c.old, c.new, 1))), "; ")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q, want %q", name, got, c.want)
		}
	}
}

// needs lists the jobs that a job waits for.
func (j workflowJob) needs() []string {
	switch n := j.Needs.(type) {
	case string:
		return []string{n}
	case []any:
		var out []string
		for _, name := range n {
			out = append(out, fmt.Sprint(name))
		}
		return out
	}
	return nil
}

func readWorkflow(t *testing.T, name string) workflow {
	t.Helper()
	var w workflow
	if err := yaml.Unmarshal([]byte(readRepoFile(t, ".github/workflows/"+name)), &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// TestReleaseWorkflow: one job per privilege, each after the one before it (ADR-0032). What is tested and then tagged is the
// digest that was built, on both architectures. No job runs in spite of a failure before it.
func TestReleaseWorkflow(t *testing.T) {
	w := readWorkflow(t, "release.yml")
	if pr, ok := trigger(w.On); pr || !ok {
		t.Error("it doesn't run on v* tags")
	}
	const digest = "${{ needs.build.outputs.digest }}"
	want := map[string]struct {
		needs, write string
		run          string // a command of the job, the whole line: "|| true" after it would hide a failure
		digest       bool   // it gets the digest that was built
	}{
		"guard":   {run: `scripts/release.sh guard "$GITHUB_REF_NAME" | tee -a "$GITHUB_OUTPUT"`},
		"build":   {needs: "guard", write: "packages", run: `scripts/release.sh build "$GITHUB_REF_NAME" | tee -a "$GITHUB_OUTPUT"`},
		"test":    {needs: "guard build", run: `DOCKER_TEST_IMAGE="ghcr.io/tilnp/cassetta@$DIGEST" scripts/docker-test.sh`, digest: true},
		"tag":     {needs: "build test", write: "packages", run: `scripts/release.sh tag "$GITHUB_REF_NAME" "$DIGEST"`, digest: true},
		"publish": {needs: "tag", write: "contents", run: `scripts/release.sh publish "$GITHUB_REF_NAME"`},
	}
	for name, job := range w.Jobs {
		c, ok := want[name]
		if !ok {
			t.Errorf("a job %s that this test doesn't know", name)
			continue
		}
		delete(want, name)
		if got := strings.Join(job.needs(), " "); got != c.needs {
			t.Errorf("%s waits for %q, want %q", name, got, c.needs)
		}
		if job.If != "" {
			t.Errorf("%s runs if %s, want only after success", name, job.If)
		}
		write := ""
		if scopes, ok := job.Permissions.(map[string]any); ok {
			for scope, access := range scopes {
				if access == "write" {
					write = scope
				}
			}
		}
		if write != c.write {
			t.Errorf("%s may write to %q, want %q", name, write, c.write)
		}
		found, gotDigest := false, false
		for _, s := range job.Steps {
			if slices.Contains(strings.Split(strings.TrimSpace(s.Run), "\n"), c.run) {
				found = true
				gotDigest = s.Env["DIGEST"] == digest
			}
		}
		if !found || gotDigest != c.digest {
			t.Errorf("%s: a step with %q: %v; it gets the digest: %v, want %v", name, c.run, found, gotDigest, c.digest)
		}
	}
	for name := range want {
		t.Errorf("no job %s", name)
	}
	// Without every tag, release.sh would take an old release for the newest and move latest back.
	for _, name := range []string{"guard", "tag", "publish"} {
		if steps := w.Jobs[name].Steps; len(steps) == 0 || steps[0].With["fetch-depth"] != 0 {
			t.Errorf("%s doesn't start with a checkout of every tag: fetch-depth: 0", name)
		}
	}
	// Without it, docker-test.sh accepts whatever version the image says it is.
	last := w.Jobs["test"].Steps[len(w.Jobs["test"].Steps)-1]
	if got := last.Env["DOCKER_TEST_VERSION"]; got != "${{ needs.guard.outputs.version }}" {
		t.Errorf("the tested version is %q, want the tag's", got)
	}
	if got := fmt.Sprint(w.Jobs["test"].Strategy.Matrix["runner"]); got != "[ubuntu-24.04 ubuntu-24.04-arm]" {
		t.Errorf("the image is tested on %s, want amd64 and arm64", got)
	}
}

// TestCIWorkflow: pull requests run make check and make e2e-browsers, those into main also make docker-test (owner,
// 2026-12-24). A failed browser test leaves its traces for a few days.
func TestCIWorkflow(t *testing.T) {
	w := readWorkflow(t, "ci.yml")
	if pr, ok := trigger(w.On); !pr || !ok {
		t.Error("it doesn't run on pull requests")
	}
	if len(w.Jobs) != 3 {
		t.Errorf("%d jobs, want 3", len(w.Jobs))
	}
	for name, c := range map[string]struct{ run, only string }{
		"check":    {"make check", ""},
		"browsers": {"make e2e-browsers", ""},
		"docker":   {"make docker-test", "github.base_ref == 'main'"},
	} {
		job := w.Jobs[name]
		if job.If != c.only {
			t.Errorf("%s runs if %q, want %q", name, job.If, c.only)
		}
		if len(job.needs()) > 0 {
			t.Errorf("%s waits for %q: each job shows its own result", name, job.needs())
		}
		runs, traces := false, false
		for _, s := range job.Steps {
			runs = runs || s.Run == c.run
			traces = traces || (strings.HasPrefix(s.Uses, "actions/upload-artifact@") && s.With["path"] == "e2e/test-results" && s.With["retention-days"] == 7)
		}
		if !runs || !traces {
			t.Errorf("%s runs %q: %v, keeps the traces 7 days: %v", name, c.run, runs, traces)
		}
	}
}
