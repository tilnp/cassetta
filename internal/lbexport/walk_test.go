package lbexport_test

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

// walk collects every line Walk yields.
func walk(ctx context.Context, a *lbexport.Archive) ([]string, error) {
	var lines []string
	err := a.Walk(ctx, func(line []byte) error {
		lines = append(lines, string(line))
		return nil
	})
	return lines, err
}

func TestWalkYieldsTheListenLinesInArchiveOrder(t *testing.T) {
	b := buildZip(t,
		entry{name: "user.json", data: `{"username": "rob"}`},
		entry{name: "listens/2023/3.jsonl", data: "{\"a\": 1}\n{\"a\": 2}\n", method: zip.Deflate},
		entry{name: "feedback.jsonl", data: "{\"not\": \"a listen\"}\n"},
		entry{name: "listens/2023/10.jsonl", data: "\r\n{\"a\": 3}\r\n\n{\"a\": 4}"},
		entry{name: "listens/2024/1.jsonl", data: ""},
	)
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`{"a": 1}`, `{"a": 2}`, `{"a": 3}`, `{"a": 4}`}
	for range 2 { // every Walk is a pass of its own
		got, err := walk(t.Context(), a)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Walk = %q, %v; want %q", got, err, want)
		}
	}
}

func TestWalkStopsAtTheCallbacksError(t *testing.T) {
	b := buildZip(t, entry{name: "listens/1.jsonl", data: "a\nb\nc\n"})
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop")
	n := 0
	err = a.Walk(t.Context(), func([]byte) error {
		if n++; n == 2 {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || n != 2 {
		t.Fatalf("err = %v after %d lines", err, n)
	}
}

// Nested archives are never opened (ADR-0018): a listen entry that holds a zip fails the walk.
func TestWalkRefusesANestedArchive(t *testing.T) {
	inner := buildZip(t, entry{name: "listens/1.jsonl", data: "{}\n"})
	for _, method := range []uint16{zip.Store, zip.Deflate} {
		b := buildZip(t, entry{name: "listens/1.jsonl", data: "{}\n"}, entry{name: "listens/2.jsonl", data: string(inner), method: method})
		a, err := open(b)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := walk(t.Context(), a)
		if !errors.Is(err, lbexport.ErrNested) || !errors.Is(err, lbexport.ErrArchive) || len(lines) != 1 {
			t.Fatalf("method %d: err = %v after %d lines, want ErrNested", method, err, len(lines))
		}
	}
	// "PK" alone, or another signature, is just a malformed line, left to the decoder.
	b := buildZip(t, entry{name: "listens/1.jsonl", data: "PK\nPK\x05\x06\n"})
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	if lines, err := walk(t.Context(), a); err != nil || len(lines) != 2 {
		t.Fatalf("lines %q, err %v", lines, err)
	}
}

func TestWalkRefusesALongLine(t *testing.T) {
	b := buildZip(t, entry{name: "listens/1.jsonl", data: "ok\n"},
		entry{name: "listens/2.jsonl", data: "ok\n" + strings.Repeat("x", 101) + "\n", method: zip.Deflate})
	a, err := lbexport.Open(bytesReader(b), int64(len(b)), limits(func(l *lbexport.Limits) { l.MaxLineBytes = 100 }))
	if err != nil {
		t.Fatal(err)
	}
	if lines, err := walk(t.Context(), a); !errors.Is(err, lbexport.ErrLineTooLong) || len(lines) != 2 {
		t.Fatalf("err = %v after %d lines, want ErrLineTooLong after 2", err, len(lines))
	}
}

func TestWalkCountsTheTotal(t *testing.T) {
	line := strings.Repeat("y", 99) + "\n"
	b := buildZip(t, entry{name: "listens/1.jsonl", data: strings.Repeat(line, 6)},
		entry{name: "listens/2.jsonl", data: strings.Repeat(line, 6), method: zip.Deflate})
	a, err := lbexport.Open(bytesReader(b), int64(len(b)), limits(func(l *lbexport.Limits) { l.MaxTotalBytes = 1000 }))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := walk(t.Context(), a); !errors.Is(err, lbexport.ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestWalkStopsWhenCanceled(t *testing.T) {
	b := buildZip(t, entry{name: "listens/1.jsonl", data: strings.Repeat("{}\n", 5000)})
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	n := 0
	err = a.Walk(ctx, func([]byte) error {
		if n++; n == 10 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || n >= 5000 {
		t.Fatalf("err = %v after %d lines", err, n)
	}
}

// countingReaderAt counts the bytes read through it while counting is on.
type countingReaderAt struct {
	r  io.ReaderAt
	on bool
	n  int
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(p, off)
	if c.on {
		c.n += n
	}
	return n, err
}

// The lines read between two checks of the context are bounded in bytes too: 255 lines of 1 MiB, each decoded, would
// take longer than a shutdown has.
func TestWalkStopsAmongLongLinesWhenCanceled(t *testing.T) {
	const size = 1 << 20
	b := buildZip(t, entry{name: "listens/1.jsonl", data: strings.Repeat(strings.Repeat("x", size-1)+"\n", 20), method: zip.Deflate})
	a, err := open(b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	n := 0
	err = a.Walk(ctx, func([]byte) error {
		n++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || n > 2 {
		t.Fatalf("Walk = %v after %d lines of 1 MiB; want canceled after at most 2", err, n)
	}
}

// A canceled walk stops within a bounded number of lines, blank ones included, and reports the cancellation even
// when it came with the last line: an entry of blank lines is no way past a shutdown.
func TestWalkStopsAmongBlankLinesWhenCanceled(t *testing.T) {
	b := buildZip(t, entry{name: "listens/1.jsonl", data: "{}\n" + strings.Repeat("\n", 1<<20)})
	r := &countingReaderAt{r: bytesReader(b)}
	a, err := lbexport.Open(r, int64(len(b)), limits(func(l *lbexport.Limits) { l.MaxLineBytes = 1 << 10 }))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = a.Walk(ctx, func([]byte) error {
		cancel()
		r.on = true
		return nil
	})
	if !errors.Is(err, context.Canceled) || r.n > 64<<10 {
		t.Fatalf("Walk = %v after %d bytes read past the cancel; want canceled within 64 KiB", err, r.n)
	}
}
