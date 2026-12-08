//go:build e2e

package main

import (
	"io"
	"net/http"
	"os"
	"regexp"
	"syscall"
	"testing"
	"time"
)

// An e2e build serves the fake ListenBrainz with its user's listens until SIGTERM.
func TestFakeLBServesTheE2EUser(t *testing.T) {
	t.Setenv("CASSETTA_E2E_FAKE_LB_ADDR", "127.0.0.1:0")
	stderr := &syncBuffer{}
	code := make(chan int, 1)
	go func() { code <- run([]string{"fake-lb"}, io.Discard, stderr) }()
	listening := regexp.MustCompile(`fake-lb listening on (\S+)`)
	var addr string
	for deadline := time.Now().Add(5 * time.Second); addr == ""; time.Sleep(10 * time.Millisecond) {
		if m := listening.FindStringSubmatch(stderr.String()); m != nil {
			addr = m[1]
		} else if time.Now().After(deadline) {
			t.Fatalf("not listening: %s", stderr)
		}
	}
	r := call(t, http.MethodGet, "http://"+addr+"/1/user/"+fakeLBUser+"/listen-count", "", "")
	if r.status != 200 || r.body != `{"payload":{"count":3}}` {
		t.Fatalf("listen-count: %d %s", r.status, r.body)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if c := <-code; c != 0 {
		t.Fatalf("exit %d: %s", c, stderr)
	}
}
