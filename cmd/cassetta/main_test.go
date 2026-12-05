package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
)

func TestRunVersionPrintsVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
	if got := out.String(); got != "cassetta dev\n" {
		t.Fatalf("stdout = %q, want %q", got, "cassetta dev\n")
	}
}

func TestRunWithoutCommandPrintsUsageAndFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte("usage: cassetta <command>")) {
		t.Fatalf("stderr = %q, want usage", errOut.String())
	}
}

func TestRunUnknownCommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"nope"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte(`unknown command "nope"`)) {
		t.Fatalf("stderr = %q, want unknown-command message", errOut.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestRunVersionFailsWhenStdoutFails(t *testing.T) {
	var errOut bytes.Buffer
	if code := run([]string{"version"}, failingWriter{}, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

// syncBuffer is a bytes.Buffer safe for the server goroutine to write while the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// waitForLog waits until a JSON log line with the given msg appears and returns it.
func waitForLog(t *testing.T, buf *syncBuffer, msg string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for line := range strings.SplitSeq(buf.String(), "\n") {
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == msg {
				return m
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %q log line; stderr:\n%s", msg, buf.String())
	return nil
}

func setServeEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CASSETTA_LISTEN_ADDR", "127.0.0.1:0")
	t.Setenv("CASSETTA_DATA_DIR", t.TempDir())
}

func TestServeExitsZeroOnSIGTERM(t *testing.T) {
	setServeEnv(t)
	var stderr syncBuffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"serve"}, io.Discard, &stderr) }()

	addr, _ := waitForLog(t, &stderr, "listening")["addr"].(string)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request to the running server: %v", err)
	}
	_ = resp.Body.Close()

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit code = %d, want 0; stderr:\n%s", c, stderr.String())
		}
	case <-time.After(api.ShutdownTimeout):
		t.Fatal("serve did not exit within the shutdown timeout")
	}
}

func TestServeFailsOnInvalidConfig(t *testing.T) {
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	var stderr bytes.Buffer
	if code := run([]string{"serve"}, io.Discard, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "CASSETTA_LOG_LEVEL") || strings.Contains(stderr.String(), "loud") {
		t.Fatalf("stderr = %q, want the variable named and its value absent", stderr.String())
	}
}

func TestServeFailsWhenTheAddressIsTaken(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	t.Setenv("CASSETTA_LISTEN_ADDR", ln.Addr().String())
	t.Setenv("CASSETTA_DATA_DIR", t.TempDir())
	if code := run([]string{"serve"}, io.Discard, io.Discard); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}
