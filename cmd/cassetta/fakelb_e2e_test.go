//go:build e2e

package main

import (
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startFake runs a fake's command until the test ends, and returns its base URL.
func startFake(t *testing.T, name, addrVar string) string {
	t.Helper()
	t.Setenv(addrVar, "127.0.0.1:0")
	stderr := &syncBuffer{}
	code := make(chan int, 1)
	go func() { code <- run([]string{name}, io.Discard, stderr) }()
	t.Cleanup(func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if c := <-code; c != 0 {
			t.Errorf("exit %d: %s", c, stderr)
		}
	})
	listening := regexp.MustCompile(name + ` listening on (\S+)`)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if m := listening.FindStringSubmatch(stderr.String()); m != nil {
			return "http://" + m[1]
		} else if time.Now().After(deadline) {
			t.Fatalf("not listening: %s", stderr)
		}
	}
}

// An e2e build serves the fake ListenBrainz with its user's listens until SIGTERM.
func TestFakeLBServesTheE2EUser(t *testing.T) {
	base := startFake(t, "fake-lb", "CASSETTA_E2E_FAKE_LB_ADDR")
	r := call(t, http.MethodGet, base+"/1/user/"+fakeLBUser+"/listen-count", "", "")
	if r.status != 200 || r.body != `{"payload":{"count":3}}` {
		t.Fatalf("listen-count: %d %s", r.status, r.body)
	}
	r = call(t, http.MethodGet, base+"/1/user/"+fakeLBUser+"/listens?count=3", "", "")
	if r.status != 200 || strings.Count(r.body, `"caa_release_mbid":"`+fakeCAARelease+`"`) != 3 {
		t.Fatalf("listens: %d %s", r.status, r.body)
	}
}

// An e2e build serves the fake archive, which a test can take down and ask how many covers it was asked for.
func TestFakeCAAServesCovers(t *testing.T) {
	base := startFake(t, "fake-caa", "CASSETTA_E2E_FAKE_CAA_ADDR")
	cover := base + "/release/" + fakeCAARelease + "/front-250"
	for _, step := range []struct {
		method, path string
		want         int
	}{{"", "", 200}, {http.MethodPut, "/e2e/down", 503}, {http.MethodPut, "/e2e/up", 200}} {
		if step.path != "" {
			if r := call(t, step.method, base+step.path, "", ""); r.status != 200 {
				t.Fatalf("%s: %d", step.path, r.status)
			}
		}
		if r := call(t, http.MethodGet, cover, "", ""); r.status != step.want {
			t.Errorf("after %q the cover is a %d, want %d", step.path, r.status, step.want)
		}
	}
	if r := call(t, http.MethodGet, base+"/e2e/requests", "", ""); r.status != 200 || r.body != "3" {
		t.Errorf("requests: %d %s, want 3", r.status, r.body)
	}
}
