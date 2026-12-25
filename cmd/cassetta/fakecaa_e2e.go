//go:build e2e

package main

import (
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/tilnp/cassetta/internal/caafake"
)

// The fake Cover Art Archive of the end-to-end tests: fake servers exist only in e2e builds (ADR-0020).
func init() { extraCommands["fake-caa"] = fakeCAA }

const (
	fakeCAAAddr    = "127.0.0.1:18082"                      // the default: Playwright points CASSETTA_E2E_CAA_BASE_URL at the address
	fakeCAARelease = "eeeeeeee-0000-4000-8000-00000000caa1" // the release of fake-lb's listens
)

// fakeCAA serves the fake Cover Art Archive on CASSETTA_E2E_FAKE_CAA_ADDR (default fakeCAAAddr) until SIGTERM or SIGINT;
// every release has a cover. Its own paths let a test steer it: GET /e2e/requests is how many covers it was asked for, PUT
// /e2e/down and /e2e/up take it down and bring it back.
func fakeCAA(_ []string, _, stderr io.Writer) int {
	addr := os.Getenv("CASSETTA_E2E_FAKE_CAA_ADDR")
	if addr == "" {
		addr = fakeCAAAddr
	}
	fake := caafake.New()
	fake.CoverEverything()
	mux := http.NewServeMux()
	mux.Handle("/", fake)
	mux.HandleFunc("GET /e2e/requests", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strconv.Itoa(fake.Fronts()))
	})
	mux.HandleFunc("PUT /e2e/down", func(http.ResponseWriter, *http.Request) { fake.SetDown(true) })
	mux.HandleFunc("PUT /e2e/up", func(http.ResponseWriter, *http.Request) { fake.SetDown(false) })
	return serveFake("fake-caa", addr, mux, stderr)
}
