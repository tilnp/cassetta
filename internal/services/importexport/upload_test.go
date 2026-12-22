package importexport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// tmpFiles lists what the temp directory holds.
func tmpFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func uploadService(t *testing.T, maxUpload int64) *Service {
	t.Helper()
	return NewService(nil, nil, nil, Options{TmpDir: filepath.Join(t.TempDir(), "tmp"), MaxUploadBytes: maxUpload})
}

// wantRule checks err is a 400 for the body's rule.
func wantRule(t *testing.T, err error, rule string) {
	t.Helper()
	var ve *errs.ValidationError
	if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0] != (errs.FieldError{Rule: rule}) {
		t.Fatalf("err = %v, want 400 %s", err, rule)
	}
}

func TestReceiveStreamsTheUploadToATempFile(t *testing.T) {
	s := uploadService(t, 1<<20)
	data := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("z"), 100_000)...)
	f, size, err := s.receive(t.Context(), iotest.HalfReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if size != int64(len(data)) {
		t.Fatalf("size = %d, want %d", size, len(data))
	}
	names := tmpFiles(t, s.opts.TmpDir)
	if len(names) != 1 || !strings.HasPrefix(names[0], "import-") || !strings.HasSuffix(names[0], ".zip") ||
		filepath.Join(s.opts.TmpDir, names[0]) != f.Name() {
		t.Fatalf("temp files %q, file %q", names, f.Name())
	}
	got, err := io.ReadAll(io.NewSectionReader(f, 0, size))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the file holds %d bytes, %v", len(got), err)
	}
	info, err := f.Stat()
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v; want 0600", info.Mode(), err)
	}
	dir, err := os.Stat(s.opts.TmpDir)
	if err != nil || dir.Mode().Perm() != 0o700 {
		t.Fatalf("temp dir mode %v, %v; want 0700", dir.Mode(), err)
	}
}

// The cap holds while streaming (ADR-0018): past it nothing is left behind.
func TestReceiveRefusesAnOversizeUpload(t *testing.T) {
	s := uploadService(t, 1000)
	at := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("z"), 996)...)
	f, _, err := s.receive(t.Context(), bytes.NewReader(at))
	if err != nil {
		t.Fatalf("an upload at the cap: %v", err)
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	if _, _, err := s.receive(t.Context(), bytes.NewReader(append(at, 'z'))); !errors.Is(err, errs.ErrTooLarge) {
		t.Fatalf("one byte over: err = %v, want ErrTooLarge", err)
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}

// The api's MaxBytesReader reports the cap as errs.ErrTooLarge while the body is read.
func TestReceivePassesTheBodysCapOn(t *testing.T) {
	s := uploadService(t, 1<<20)
	body := io.MultiReader(strings.NewReader("PK\x03\x04data"), iotest.ErrReader(errs.ErrTooLarge))
	if _, _, err := s.receive(t.Context(), body); !errors.Is(err, errs.ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}

// The type is decided by the magic bytes, not by the name or Content-Type, before anything is written.
func TestReceiveRefusesWhatIsNoZip(t *testing.T) {
	s := uploadService(t, 1<<20)
	for _, data := range []string{"", "P", "PK\x03", "PK\x05\x06" + strings.Repeat("\x00", 18), "listened_at\n1\n", "\x1f\x8b\x08\x00"} {
		_, _, err := s.receive(t.Context(), strings.NewReader(data))
		wantRule(t, err, "zip")
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}

func TestReceiveFailsCleanlyWhenTheBodyBreaks(t *testing.T) {
	s := uploadService(t, 1<<20)
	broken := errors.New("connection reset")
	_, _, err := s.receive(t.Context(), io.MultiReader(strings.NewReader("PK\x03\x04data"), iotest.ErrReader(broken)))
	wantRule(t, err, "read")
	// A client that went away: its request's context is canceled, and the error says so (ADR-0025).
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err = s.receive(ctx, io.MultiReader(strings.NewReader("PK\x03\x04data"), iotest.ErrReader(broken)))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}

// A body cut off within the magic bytes is no zip that is too short (A8): net/http says io.ErrUnexpectedEOF for it, and
// io.EOF only for a complete body. A client that hung up is an aborted request, as after the magic bytes (ADR-0025).
func TestReceiveTellsACutBodyFromAShortOne(t *testing.T) {
	s := uploadService(t, 1<<20)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	for _, head := range []string{"", "P", "PK", "PK\x03"} {
		cut := func() io.Reader {
			return io.MultiReader(strings.NewReader(head), iotest.ErrReader(io.ErrUnexpectedEOF))
		}
		if _, _, err := s.receive(gone, cut()); !errors.Is(err, context.Canceled) {
			t.Errorf("%q, then a hang-up: %v, want context.Canceled", head, err)
		}
		_, _, err := s.receive(t.Context(), cut())
		wantRule(t, err, "read")
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}

// An upload past its read deadline (the api's idle or absolute timeout) is a 400 "read", not a hang-up, though
// net/http cancels the request's context when the read fails: the client is still there to be told.
func TestReceiveReportsATimedOutBody(t *testing.T) {
	s := uploadService(t, 1<<20)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	timedOut := fmt.Errorf("read tcp: %w", os.ErrDeadlineExceeded)
	for _, head := range []string{"PK\x03\x04data", "PK"} { // after the magic bytes, and within them
		_, _, err := s.receive(ctx, io.MultiReader(strings.NewReader(head), iotest.ErrReader(timedOut)))
		wantRule(t, err, "read")
	}
	if names := tmpFiles(t, s.opts.TmpDir); len(names) != 0 {
		t.Fatalf("left %q", names)
	}
}
