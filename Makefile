# Cassetta developer tasks. `make check` is the gate before every push, and CI runs it again on every pull request (ADR-0032).
SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help
MAKEFLAGS += --no-print-directory

GO_TOOL  := go tool -modfile=tools/go.mod
# Not ./... or ./web/...: npm packages may ship Go code under web/node_modules, which must not be tested, linted or scanned.
GO_PKGS  := ./cmd/... ./internal/... ./web
# The packages with files only an e2e build compiles (ADR-0020): tested and linted with the tag as well.
E2E_GO_PKGS := ./internal/lbclient/... ./internal/caaclient/... ./internal/api/opener/... ./cmd/cassetta/...
WEB      := web
WEB_DEPS := $(WEB)/node_modules/.package-lock.json
# The Go binary embeds the web bundle (package web), so every Go target needs it built first.
WEB_DIST := $(WEB)/dist/index.html
# From the working tree, not the git index: a deleted or new file must not break or skip the build. The directories
# are listed too, web/ itself included: deleting a file or a whole directory drops it from this list but changes its
# parent directory's mtime, which triggers a build. -L follows symlinks as Vite does, so a linked file or directory is
# tracked through its target.
WEB_SRC  := $(WEB) $(shell find -L $(WEB)/src $(WEB)/public \( -type f -o -type d \) 2>/dev/null) $(wildcard $(WEB)/index.html $(WEB)/vite.config.ts $(WEB)/tsconfig.json)
# make splits prerequisites on whitespace, ends them at ':', ';', '|' or '=', reads "a(b)" as an archive member, and
# expands '%', '$', '#', '\' and globs in them, so such a name can't be tracked: building the bundle stops and names
# it, before the rule could break every target.
WEB_BAD  := $(shell find -L $(WEB)/src $(WEB)/public -name '*[][:space:]:;*?%$$\#\\=|()]*' -print -quit 2>/dev/null)
ifneq ($(WEB_BAD),)
WEB_SRC  := web-src-names
endif
E2E      := e2e
E2E_DEPS := $(E2E)/node_modules/.package-lock.json
# sqlc's config; the tests point it at a copy.
SQLC_CONFIG := internal/persistence/sqlite/sqlc.yaml
# Tracked files must not mention the private predecessor project. The brackets keep this line from matching itself.
REF_PATTERN := lb[-]wrapped|listenbrainz[-]wrapped

.PHONY: help check check-go check-web test fmt build gen tzdata notices hooks refcheck cfcheck sqlc-check actionlint \
        go-build go-test go-lint go-fmt-check go-vuln \
        web-check web-test web-lint web-typecheck web-format-check web-audit \
        e2e e2e-browsers e2e-firefox e2e-webkit e2e-bin e2e-check screenshots docker docker-test hooks-bash32 web-src-names bench

help: ## List the targets
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-17s %s\n", $$1, $$2}'

# CI runs the two parts at the same time (ADR-0032). A new check goes into one of them, never into check itself:
# TestCIRunsEverything fails if CI misses a command of check or of e2e-browsers.
check: check-go check-web ## Everything that must pass before a push
	@echo "make check: all green"

check-go: refcheck cfcheck actionlint sqlc-check go-fmt-check go-lint go-test go-vuln ## The first part of check: the repository's own rules, and Go

check-web: web-check e2e-check e2e ## The second part of check: web, and the browser tests in Chromium

test: go-test web-test ## All tests

fmt: $(WEB_DEPS) $(E2E_DEPS) ## Format Go, web and e2e files in place
	$(GO_TOOL) golangci-lint fmt
	cd $(WEB) && npx prettier --write .
	cd $(E2E) && npx prettier --write .

# Build output goes only into the gitignored bin/ (TestMakefileGoBuildsWriteToBin): a bare `go build ./cmd/...` at
# the root writes ./cassetta, which was committed once.
build: $(WEB_DIST) ## Build the web bundle and a static binary into bin/
	CGO_ENABLED=0 go build -trimpath -o bin/cassetta ./cmd/cassetta

go-build: $(WEB_DIST) ## Compile every Go package; executables go into bin/, never the root
	CGO_ENABLED=0 go build -o bin/ $(GO_PKGS)

gen: tzdata notices $(WEB_DEPS) ## Regenerate code from the OpenAPI spec (internal/api/gen, web/src/api/schema.d.ts) and the SQL queries (sqlc); copy the tzdata; THIRD_PARTY_NOTICES
	$(GO_TOOL) oapi-codegen -config internal/api/gen/oapi-codegen.yaml docs/api/openapi.yaml
	cd $(WEB) && npm run gen:api
	$(GO_TOOL) sqlc -f $(SQLC_CONFIG) generate

# ADR-0014: zone rules come only from the Go toolchain's tzdata. domain/time embeds a copy of its zoneinfo.zip, and
# TestEmbeddedTZDataIsTheToolchains fails until this has run after a toolchain update.
TZDATA_DIR := internal/domain/time
tzdata: ## Copy the Go toolchain's zoneinfo.zip and its tzdata version into internal/domain/time
	go run ./internal/gen/tzdata $(TZDATA_DIR)

# ADR-0031: what is shipped, with its licenses. TestNoticesAreCurrent fails until this has run after a dependency changed.
notices: $(WEB_DEPS) ## Write THIRD_PARTY_NOTICES: the licenses of everything Cassetta ships
	go run ./internal/gen/notices .

# sqlc diff compares only the files sqlc would generate; the test finds the others, which still compile.
sqlc-check: ## Fail if the sqlc-generated code is stale (run make gen)
	$(GO_TOOL) sqlc -f $(SQLC_CONFIG) diff
	SQLC_CONFIG="$(abspath $(SQLC_CONFIG))" go test -count=1 -run '^TestSQLCGeneratesEveryFile$$' ./internal/buildtest

hooks: ## Use the repo's git hooks (.githooks/)
	git config core.hooksPath .githooks
	@echo "git hooks: .githooks"

refcheck: ## Fail if a tracked file or path mentions the predecessor project
	@if git ls-files | grep -iE '$(REF_PATTERN)' || git grep -nIiE '$(REF_PATTERN)'; then \
		echo "refcheck: forbidden reference found (see above)"; exit 1; fi

# Raw invisible characters (zero-width space, word joiner, BOM, …) hide in diffs, and a raw combining mark makes a
# decomposed letter look composed; tests write them as escapes. The allowlists are archtest.FormatCharAllowlist and
# archtest.GoLiteralAllowlist (testdata files only), both empty.
cfcheck: ## Fail on a raw format character (Cf) in any repo text file, or a raw combining mark (Mn, Me) or Cf in a Go literal
	go test -count=1 -run '^(TestRepoFilesHaveNoFormatChars|TestRepoGoLiteralsHaveNoRawMarks)$$' ./internal/archtest

# ADR-0032. Without shellcheck and pyflakes, which it would run if the machine has them. A module file of its own: it
# doesn't compile with the yaml version of tools/go.mod's other tools (#123). WORKFLOWS: other files, for the test.
WORKFLOWS :=
actionlint: ## Check the GitHub Actions workflows
	go tool -modfile=tools/actionlint/go.mod actionlint -shellcheck= -pyflakes= $(WORKFLOWS)

# The race detector needs cgo and a C compiler for the tests only; the shipped binary stays CGO_ENABLED=0 (ADR-0003).
go-test: $(WEB_DIST) ## Go tests with the race detector, and the e2e build's own files (-tags e2e)
	CGO_ENABLED=1 go test -race -count=1 $(GO_PKGS)
	CGO_ENABLED=1 go test -race -count=1 -tags e2e $(E2E_GO_PKGS)

# ADR-0013: 1M synthetic listens; fails below the ingest floor. Not part of make check (minutes, machine-dependent).
bench: $(WEB_DIST) ## Benchmarks at 1M listens: ingest (>= 10,000 listens/s), bulk operations, import heap (<= 64 MiB), backup and restore, stats and Rewind p95 (CASSETTA_BENCH_EXPORT: also a real export)
	go test -tags bench -run '^TestBench' -count=1 -timeout 90m -v ./internal/bench/

go-lint: $(WEB_DIST) ## golangci-lint, also over the e2e build's own files
	$(GO_TOOL) golangci-lint run $(GO_PKGS)
	$(GO_TOOL) golangci-lint run --build-tags bench,e2e $(E2E_GO_PKGS)

go-fmt-check: ## Fail if Go files need formatting
	$(GO_TOOL) golangci-lint fmt --diff

go-vuln: $(WEB_DIST) ## Known vulnerabilities in Go dependencies
	$(GO_TOOL) govulncheck $(GO_PKGS)

$(WEB_DIST): $(WEB_DEPS) $(WEB_SRC)
	cd $(WEB) && npm run build

web-src-names:
	$(error a file or directory name under $(WEB)/src or $(WEB)/public contains whitespace or a character make treats specially, which make cannot track: "$(WEB_BAD)")

$(WEB_DEPS): $(WEB)/package.json $(WEB)/package-lock.json
	cd $(WEB) && npm ci --no-audit --no-fund

web-check: web-format-check web-lint web-typecheck web-test web-audit ## All web checks

web-test: $(WEB_DEPS) ## Web unit and component tests
	cd $(WEB) && npm test

web-lint: $(WEB_DEPS) ## ESLint
	cd $(WEB) && npm run lint

web-typecheck: $(WEB_DEPS) ## TypeScript
	cd $(WEB) && npm run typecheck

web-format-check: $(WEB_DEPS) ## Prettier
	cd $(WEB) && npm run format:check

web-audit: $(WEB_DEPS) ## Known vulnerabilities in runtime web dependencies
	cd $(WEB) && npm audit --omit=dev

# End-to-end (ADR-0023): Playwright + axe against a binary built with the e2e tag (ADR-0020). The Playwright config
# gives each run a fresh, empty data directory under the OS temp directory.
$(E2E_DEPS): $(E2E)/package.json $(E2E)/package-lock.json
	cd $(E2E) && npm ci --no-audit --no-fund
	cd $(E2E) && npx playwright install chromium

e2e-bin: $(WEB_DIST) ## Build bin/cassetta-e2e (-tags e2e)
	CGO_ENABLED=0 go build -tags e2e -trimpath -o bin/cassetta-e2e ./cmd/cassetta

# Always Chromium: an E2E_BROWSER exported by the caller must not take it out of `make check`.
e2e: e2e-bin $(E2E_DEPS) ## Playwright smoke and flow tests against bin/cassetta-e2e, in Chromium
	cd $(E2E) && E2E_BROWSER=chromium npx playwright test

# SHARD=1/2 runs the first half of a browser's tests (CI, ADR-0032). Only make's own argument counts: one exported by the
# caller must not leave tests out.
SHARD :=
SHARD_ARG = $(if $(SHARD), --shard=$(SHARD))

# Not in `make check` (owner, 2026-12-23), but before every PR. The install does nothing once the browser is there.
# One browser after the other, also with make -j: each run empties e2e/test-results first. (make before 4.4 then runs everything
# one by one.)
.NOTPARALLEL: e2e-browsers
e2e-browsers: e2e-firefox e2e-webkit ## The same tests in Firefox and in WebKit: before opening every PR

e2e-firefox: e2e-bin $(E2E_DEPS) ## The same tests in Firefox; SHARD=1/2: only the first half
	cd $(E2E) && npx playwright install firefox
	cd $(E2E) && E2E_BROWSER=firefox npx playwright test$(SHARD_ARG)

e2e-webkit: e2e-bin $(E2E_DEPS) ## The same tests in WebKit; SHARD=1/2: only the first half
	cd $(E2E) && npx playwright install webkit
	cd $(E2E) && E2E_BROWSER=webkit npx playwright test$(SHARD_ARG)

# e2e-bin: servers.test.ts starts the servers, and kills their Playwright runner.
e2e-check: e2e-bin $(E2E_DEPS) ## Format and type checks of the e2e tests, and their helpers' unit tests
	cd $(E2E) && npm run format:check
	cd $(E2E) && npm run typecheck
	cd $(E2E) && npm run -s test:unit

# Only made-up listens (internal/synth), in a fresh instance of the e2e build: nothing of a real library, .env or data/.
screenshots: e2e-bin $(E2E_DEPS) ## Write docs/images: the README's screenshots, from made-up listens
	go run ./internal/gen/demoexport bin/demo-export.zip e2e_listener
	cd $(E2E) && E2E_BROWSER=chromium E2E_DEMO_EXPORT=../bin/demo-export.zip npx playwright test -c playwright.screenshots.config.ts

docker: ## Build the Docker image cassetta:dev
	docker build --build-arg VERSION=dev --build-arg REVISION="$$(git rev-parse HEAD)" \
	  --build-arg CREATED="$$(git log -1 --format=%cI)" -t cassetta:dev .

# The git hooks and scripts run on bash 3.2, macOS's default (owner decision, 2026-12-22): their tests, as a static
# binary, in a container whose bash is 3.2. Built for the container, not for the host, which may be macOS.
# --init: a process 1 that reaps what a killed test leaves, which the test binary wouldn't.
hooks-bash32: ## Run the hook and script tests on bash 3.2 (needs Docker)
	arch=$$(docker version --format '{{.Server.Arch}}'); \
	  CGO_ENABLED=0 GOOS=linux GOARCH=$$arch go test -c -o bin/buildtest.test ./internal/buildtest
	docker build --quiet -t cassetta:bash32 - < scripts/bash32.Dockerfile >/dev/null
	docker run --rm --init -v "$(CURDIR)":/src:ro -w /src/internal/buildtest cassetta:bash32 \
	  /src/bin/buildtest.test -test.run '^Test(PreCommit|PrePush|DockerTest|Release)'

docker-test: $(E2E_DEPS) hooks-bash32 ## Build the image and check it: non-root, static, license files, HEALTHCHECK, healthy on an empty /data, the Playwright smoke; the hook tests on bash 3.2; DOCKER_TEST_IMAGE=<tag or digest>: check that image instead (needs Docker)
	scripts/docker-test.sh
