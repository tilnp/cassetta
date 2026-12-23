package auth_test

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/persistence"
)

// holdWriter takes the database's one writer, as a long import batch or a timezone rebuild does, until release is called
// or the test ends.
func (f *fixture) holdWriter(t *testing.T) (release func()) {
	t.Helper()
	held, free, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctx := context.WithoutCancel(t.Context()) // the cleanup runs after the test's context has ended
	go func() {
		defer close(done)
		if err := f.store.Write(ctx, func(persistence.Tx) error { close(held); <-free; return nil }); err != nil {
			t.Errorf("the transaction that holds the writer: %v", err)
		}
	}()
	<-held
	released := false
	release = func() {
		if !released {
			released = true
			close(free)
			<-done
		}
	}
	t.Cleanup(release)
	return release
}

// A sign-out whose cookie names no session has nothing to write: it never waits for the writer, so no guest can queue
// for it with a made-up cookie.
func TestLogoutOfAnUnknownTokenDoesntWaitForTheWriter(t *testing.T) {
	f := newFixture(t)
	release := f.holdWriter(t)
	errc := make(chan error, 1)
	go func() {
		errc <- f.svc.Logout(t.Context(), base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	}()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("Logout = %v, want nil", err)
		}
	case <-time.After(2 * time.Second):
		release()
		t.Fatalf("a sign-out without a session waited for the writer, then returned %v", <-errc)
	}
}
