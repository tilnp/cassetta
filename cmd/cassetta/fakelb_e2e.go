//go:build e2e

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
// SIGINT, with fakeLBListens listens of fakeLBUser. It prints the address it listens on.
func fakeLB(_ []string, _, stderr io.Writer) int {
	addr := os.Getenv("CASSETTA_E2E_FAKE_LB_ADDR")
	if addr == "" {
		addr = fakeLBAddr
	}
	fake := lbfake.New()
	fake.AddUser(fakeLBUser)
	for i := range fakeLBListens {
		fake.Add(fakeLBUser, lbfake.Listen(1_700_000_000+int64(i)*300, fmt.Sprintf("e2e-msid-%d", i), "E2E Artist",
			fmt.Sprintf("Song %d", i+1)))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "fake-lb: %v\n", err)
		return 1
	}
	srv := &http.Server{Handler: fake, ReadHeaderTimeout: 5 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	_, _ = fmt.Fprintf(stderr, "fake-lb listening on %s\n", ln.Addr())
	select {
	case <-ctx.Done():
	case err := <-done:
		_, _ = fmt.Fprintf(stderr, "fake-lb: %v\n", err)
		return 1
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return 1
	}
	return 0
}
