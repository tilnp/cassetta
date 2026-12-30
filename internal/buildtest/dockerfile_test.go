package buildtest

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// buildStage is one stage of the Dockerfile: its FROM, and its instructions with the continued lines joined.
type buildStage struct {
	flags, image, name string
	instructions       []string
}

var fromLine = regexp.MustCompile(`^FROM\s+((?:--\S+\s+)*)(\S+)(?:\s+AS\s+(\S+))?$`)

// dockerStages splits a Dockerfile into its stages; what comes before the first FROM is refused unless it is a comment.
func dockerStages(dockerfile string) ([]buildStage, error) {
	var lines []string
	joined := ""
	for line := range strings.Lines(dockerfile) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if head, ok := strings.CutSuffix(line, "\\"); ok {
			joined += strings.TrimSpace(head) + " "
			continue
		}
		lines = append(lines, joined+line)
		joined = ""
	}
	var stages []buildStage
	for _, line := range lines {
		if m := fromLine.FindStringSubmatch(line); m != nil {
			stages = append(stages, buildStage{flags: strings.TrimSpace(m[1]), image: m[2], name: m[3]})
			continue
		}
		if len(stages) == 0 || strings.HasPrefix(line, "FROM") {
			return nil, fmt.Errorf("not understood: %s", line)
		}
		last := &stages[len(stages)-1]
		last.instructions = append(last.instructions, line)
	}
	return stages, nil
}

var pinnedImage = regexp.MustCompile(`^[a-z0-9./-]+:[A-Za-z0-9._-]+@sha256:[0-9a-f]{64}$`)

// unpinned lists the images a Dockerfile downloads that aren't pinned by digest, next to their tag (ADR-0032): the base
// images, those of COPY --from and RUN --mount, and a "# syntax" frontend. A stage's name is no image.
func unpinned(dockerfile string) ([]string, error) {
	stages, err := dockerStages(dockerfile)
	if err != nil {
		return nil, err
	}
	var out []string
	for line := range strings.Lines(dockerfile) {
		if m := regexp.MustCompile(`(?i)^#\s*syntax\s*=\s*(\S+)`).FindStringSubmatch(line); m != nil && !pinnedImage.MatchString(m[1]) {
			out = append(out, m[1])
		}
	}
	names := map[string]bool{}
	for _, s := range stages {
		images := []string{s.image}
		for _, i := range s.instructions {
			for _, m := range regexp.MustCompile(`(?:--from=|[,=]from=)([^\s,]+)`).FindAllStringSubmatch(i, -1) {
				images = append(images, m[1])
			}
		}
		for _, image := range images {
			if !names[image] && !pinnedImage.MatchString(image) {
				out = append(out, image)
			}
		}
		if s.name != "" {
			names[s.name] = true
		}
	}
	return out, nil
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func repoStages(t *testing.T) []buildStage {
	t.Helper()
	stages, err := dockerStages(readRepoFile(t, "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if len(stages) != 3 || stages[0].name != "web" || stages[1].name != "go" {
		t.Fatalf("stages %+v, want web, go and the runtime", stages)
	}
	return stages
}

func TestDockerfileImagesArePinned(t *testing.T) {
	got, err := unpinned(readRepoFile(t, "Dockerfile"))
	if err != nil || len(got) > 0 {
		t.Errorf("not pinned by digest: %q (%v)", got, err)
	}
}

func TestUnpinned(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("0a", 32)
	for name, tc := range map[string]struct{ dockerfile, want string }{
		"pinned":            {"FROM node:24" + digest + " AS web\nFROM web\nCOPY --from=web /a /a", ""},
		"a tag":             {"FROM node:24", "node:24"},
		"a digest alone":    {"FROM node" + digest, "node" + digest},
		"a short digest":    {"FROM node:24@sha256:0a0a", "node:24@sha256:0a0a"},
		"with a platform":   {"FROM --platform=$BUILDPLATFORM golang:1 AS go", "golang:1"},
		"copied from":       {"FROM node:24" + digest + "\nCOPY --from=busybox:1 /a /a", "busybox:1"},
		"mounted":           {"FROM node:24" + digest + "\nRUN --mount=type=bind,from=busybox:1 \\\n  ls", "busybox:1"},
		"a moving frontend": {"# syntax=docker/dockerfile:1\nFROM node:24" + digest, "docker/dockerfile:1"},
	} {
		got, err := unpinned(tc.dockerfile)
		if err != nil || strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %q (%v), want %q", name, got, err, tc.want)
		}
	}
}

// TestDockerfileVersions: the image is built with the Go that go.mod names, the one the tests run with, and with a Node that
// package.json allows.
func TestDockerfileVersions(t *testing.T) {
	stages := repoStages(t)
	toolchain := regexp.MustCompile(`(?m)^toolchain go(\S+)$`).FindStringSubmatch(readRepoFile(t, "go.mod"))
	if toolchain == nil || !strings.HasPrefix(stages[1].image, "golang:"+toolchain[1]+"-") {
		t.Errorf("the go stage uses %s, go.mod's toolchain is %q", stages[1].image, toolchain)
	}
	var pkg struct {
		Engines struct{ Node string } `json:"engines"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "web/package.json")), &pkg); err != nil {
		t.Fatal(err)
	}
	major := regexp.MustCompile(`^>=(\d+) <\d+$`).FindStringSubmatch(pkg.Engines.Node)
	if major == nil || !strings.HasPrefix(stages[0].image, "node:"+major[1]+".") {
		t.Errorf("the web stage uses %s, package.json wants Node %q", stages[0].image, pkg.Engines.Node)
	}
}

// TestDockerfileBuildsForEveryPlatform: the build stages run on the machine that builds, Go compiles for the platform asked
// for, and the last stage only copies: an image for another architecture needs no emulation (ADR-0032).
func TestDockerfileBuildsForEveryPlatform(t *testing.T) {
	stages := repoStages(t)
	for _, s := range stages[:2] {
		if s.flags != "--platform=$BUILDPLATFORM" {
			t.Errorf("the %s stage has the flags %q, want --platform=$BUILDPLATFORM", s.name, s.flags)
		}
	}
	goStage := strings.Join(stages[1].instructions, "\n")
	for _, want := range []string{"ARG TARGETOS TARGETARCH", "CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build "} {
		if !strings.Contains(goStage, want) {
			t.Errorf("the go stage lacks %q", want)
		}
	}
	if stages[2].flags != "" {
		t.Errorf("the runtime has the flags %q, want the platform asked for", stages[2].flags)
	}
	for _, i := range stages[2].instructions {
		if strings.HasPrefix(i, "RUN ") {
			t.Errorf("the runtime runs a command, which needs emulation for another architecture: %s", i)
		}
	}
}

// TestDockerfileReleaseNotes: the web bundle is built for the image's version, with the changelog, or the About page has no "New in".
// The changelog and the version come after the packages are installed, so that they don't download those again.
func TestDockerfileReleaseNotes(t *testing.T) {
	web := repoStages(t)[0].instructions
	last := -1
	for _, want := range []string{"WORKDIR /src/web", "RUN npm ci --no-audit --no-fund", "COPY CHANGELOG.md ../", "ARG VERSION=dev", "RUN CASSETTA_BUILD_VERSION=${VERSION} npm run build"} {
		at := slices.Index(web, want)
		if at <= last {
			t.Errorf("the web stage has %q at %d, want it after %d", want, at, last)
		}
		last = at
	}
	for line := range strings.Lines(readRepoFile(t, ".dockerignore")) {
		if line = strings.TrimSpace(line); line == "*" || strings.HasSuffix(line, ".md") {
			t.Errorf(".dockerignore has %q: is CHANGELOG.md still in the build?", line)
		}
	}
}

// TestDockerfileLabels: the OCI labels say what the image is, where it comes from and under which license. Version, commit and
// time are given to the build; the label's version and the binary's come from the same argument.
func TestDockerfileLabels(t *testing.T) {
	stages := repoStages(t)
	runtime := strings.Join(stages[2].instructions, "\n") + "\n"
	const repo = "https://github.com/tilnp/cassetta"
	for label, want := range map[string]string{
		"title": "Cassetta", "url": repo, "source": repo, "documentation": repo + "/blob/main/docs/deploy.md", "licenses": "MIT",
		"version": "${VERSION}", "revision": "${REVISION}", "created": "${CREATED}",
	} {
		if !strings.Contains(runtime, `org.opencontainers.image.`+label+`="`+want+`"`) {
			t.Errorf("no label org.opencontainers.image.%s=%q", label, want)
		}
	}
	if !regexp.MustCompile(`org\.opencontainers\.image\.description="[^"]{20,}"`).MatchString(runtime) {
		t.Error("no description")
	}
	for i, args := range map[int][]string{1: {"ARG VERSION=dev"}, 2: {"ARG VERSION=dev", "ARG REVISION=", "ARG CREATED="}} {
		for _, arg := range args {
			if !strings.Contains("\n"+strings.Join(stages[i].instructions, "\n")+"\n", "\n"+arg+"\n") {
				t.Errorf("stage %d lacks %q", i, arg)
			}
		}
	}
}
