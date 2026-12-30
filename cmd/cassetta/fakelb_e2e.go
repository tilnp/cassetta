//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbfake"
)

// The fake ListenBrainz of the end-to-end tests: fake servers exist only in e2e builds (ADR-0020).
func init() { extraCommands["fake-lb"] = fakeLB }

// Its defaults: Playwright points the e2e binary's CASSETTA_E2E_LB_BASE_URL at the address and sets up the user.
const (
	fakeLBAddr    = "127.0.0.1:18081"
	fakeLBUser    = "e2e_listener"
	fakeLBListens = 3
)

// fakeLB serves the fake ListenBrainz API on CASSETTA_E2E_FAKE_LB_ADDR (default fakeLBAddr) until SIGTERM or
// SIGINT, with fakeLBListens listens of fakeLBUser. It prints the address it listens on. Its own paths let a test steer it:
// PUT /e2e/html answers the next request with an HTML page instead of JSON, as LB does now and then (ADR-0017), and GET
// /e2e/queued is how many such pages it hasn't sent yet.
func fakeLB(_ []string, _, stderr io.Writer) int {
	addr := os.Getenv("CASSETTA_E2E_FAKE_LB_ADDR")
	if addr == "" {
		addr = fakeLBAddr
	}
	fake := lbfake.New()
	fake.AddUser(fakeLBUser)
	for i := range fakeLBListens {
		fake.Add(fakeLBUser, lbfake.ListenJSON(listen.Raw{ // as lbExport in e2e/tests/zip.ts
			ListenedAt:    json.Number(strconv.FormatInt(1_700_000_000+int64(i)*300, 10)),
			RecordingMSID: fmt.Sprintf("e2e-msid-%d", i), ArtistName: "E2E Artist", TrackName: fmt.Sprintf("Song %d", i+1),
			ReleaseName: "E2E Album",
			Mapping: listen.Mapping{
				RecordingMBID:  fmt.Sprintf("eeeeeeee-0000-4000-8000-%012d", i+1),
				ReleaseMBID:    fakeCAARelease,
				CAAReleaseMBID: fakeCAARelease,
			},
		}))
	}
	mux := http.NewServeMux()
	mux.Handle("/", fake)
	mux.HandleFunc("PUT /e2e/html", func(http.ResponseWriter, *http.Request) { fake.Enqueue(lbfake.HTMLPage("")) })
	mux.HandleFunc("GET /e2e/queued", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strconv.Itoa(fake.Queued()))
	})
	return serveFake("fake-lb", addr, mux, stderr)
}
