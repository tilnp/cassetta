package joblock_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/joblock"
)

// helperEnv makes the test binary act as another process that tries the lock: it waits for a line on stdin, tries,
// prints "locked" or "busy", then holds what it got until stdin closes or it is killed.
const helperEnv = "CASSETTA_JOBLOCK_HELPER_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(helperEnv); dir != "" {
		os.Exit(helper(dir))
	}
	os.Exit(m.Run())
}

func helper(dir string) int {
	in := bufio.NewReader(os.Stdin)
	if _, err := in.ReadString('\n'); err != nil {
		return 1
	}
	release, err := joblock.New(dir).TryAcquire()
	switch {
	case err == nil:
		fmt.Println("locked")
	case errors.Is(err, errs.ErrBusy):
		fmt.Println("busy")
	default:
		fmt.Println("error")
		return 1
	}
	_, _ = io.Copy(io.Discard, in) // hold until stdin closes
	if release != nil {
		_ = release()
	}
	return 0
}

type helperProc struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startHelper(t *testing.T, dir string) *helperProc {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") //nolint:gosec // re-runs this test binary as the helper
	cmd.Env = append(os.Environ(), helperEnv+"="+dir)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h := &helperProc{cmd: cmd, in: in, out: bufio.NewReader(out)}
	t.Cleanup(func() {
		_ = h.in.Close()
		_ = h.cmd.Process.Kill()
		_ = h.cmd.Wait()
	})
	return h
}

// try tells the helper to try the lock and returns its answer.
func (h *helperProc) try(t *testing.T) string {
	t.Helper()
	if _, err := io.WriteString(h.in, "go\n"); err != nil {
		t.Fatal(err)
	}
	line, err := h.out.ReadString('\n')
	if err != nil {
		t.Fatalf("helper: %v", err)
	}
	return line[:len(line)-1]
}

// TestExactlyOneHolder: goroutines and another process try at once; exactly one gets the lock (ADR-0017).
func TestExactlyOneHolder(t *testing.T) {
	dir := t.TempDir()
	lock := joblock.New(dir)
	h := startHelper(t, dir)

	const n = 32
	var (
		start    = make(chan struct{})
		tried    sync.WaitGroup
		done     sync.WaitGroup
		holders  atomic.Int32
		helperOK = make(chan string, 1)
	)
	tried.Add(n)
	done.Add(n)
	for range n {
		go func() {
			defer done.Done()
			<-start
			release, err := lock.TryAcquire()
			tried.Done()
			if err != nil {
				if !errors.Is(err, errs.ErrBusy) {
					t.Errorf("TryAcquire: %v, want ErrBusy", err)
				}
				return
			}
			holders.Add(1)
			tried.Wait() // hold until every goroutine has tried
			<-helperOK   // and the other process too
			if err := release(); err != nil {
				t.Errorf("release: %v", err)
			}
		}()
	}
	close(start)
	got := h.try(t)
	tried.Wait()
	if got == "locked" {
		holders.Add(1)
	} else if got != "busy" {
		t.Fatalf("helper answered %q", got)
	}
	close(helperOK)
	done.Wait()
	if c := holders.Load(); c != 1 {
		t.Fatalf("%d holders, want exactly 1", c)
	}
}

// TestLockFreedWhenTheHolderDies: the kernel releases a flock when its process dies, so a crash leaves no stale lock.
func TestLockFreedWhenTheHolderDies(t *testing.T) {
	dir := t.TempDir()
	h := startHelper(t, dir)
	if got := h.try(t); got != "locked" {
		t.Fatalf("helper answered %q, want locked", got)
	}
	lock := joblock.New(dir)
	if _, err := lock.TryAcquire(); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("TryAcquire while another process holds it: %v, want ErrBusy", err)
	}
	if err := h.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = h.cmd.Wait()
	deadline := time.Now().Add(5 * time.Second)
	for {
		release, err := lock.TryAcquire()
		if err == nil {
			_ = release()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("lock still taken after its holder was killed: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestReleaseAndReacquire(t *testing.T) {
	lock := joblock.New(t.TempDir())
	release, err := lock.TryAcquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.TryAcquire(); !errors.Is(err, errs.ErrBusy) {
		t.Fatalf("second TryAcquire in the same process: %v, want ErrBusy", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatalf("a second release must be harmless: %v", err)
	}
	release, err = lock.TryAcquire()
	if err != nil {
		t.Fatalf("TryAcquire after release: %v", err)
	}
	_ = release()
}

func TestTryAcquireFailsOnAMissingDirectory(t *testing.T) {
	_, err := joblock.New(filepath.Join(t.TempDir(), "missing")).TryAcquire()
	if err == nil || errors.Is(err, errs.ErrBusy) {
		t.Fatalf("err = %v, want an error that is not ErrBusy", err)
	}
}
