package safezip

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// readLines reads every line of in, copying each (the reader reuses its buffer).
func readLines(in io.Reader, maxLine int) ([]string, error) {
	lr := newLineReader(maxLine)
	lr.reset(in)
	var out []string
	for {
		line, err := lr.next(context.Background())
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, string(line))
	}
}

func TestLineReaderSplitsLines(t *testing.T) {
	cases := map[string][]string{
		"":                           nil,
		"a":                          {"a"},
		"a\n":                        {"a"},
		"a\nb":                       {"a", "b"},
		"a\r\nb\r\n":                 {"a", "b"},
		"a\rb\n":                     {"a\rb"},
		"a\r":                        {"a"},
		"\n\n a \n\t\n\r\n  \r\nb\n": {" a ", "b"},
		"{\"x\": 1}\n{\"y\": 2}\n":   {`{"x": 1}`, `{"y": 2}`},
		" \r \n\r\r\n\t\r\t":         nil,          // blank: only JSON whitespace (space, tab, CR)
		"\v\n\f\n":                   {"\v", "\f"}, // no JSON whitespace: a line, which the decoder refuses
	}
	for in, want := range cases {
		for _, r := range []io.Reader{strings.NewReader(in), iotest.OneByteReader(strings.NewReader(in))} {
			got, err := readLines(r, 16)
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%q: %q, %v; want %q", in, got, err, want)
			}
		}
	}
}

// The limit is on a line without its line break (\n or \r\n), exactly.
func TestLineReaderLimit(t *testing.T) {
	const limit = 10
	at, over := strings.Repeat("x", limit), strings.Repeat("x", limit+1)
	for in, tooLong := range map[string]bool{
		at + "\n": false, at + "\r\n": false, at: false, at + "\r": false, "a\n" + at + "\nb": false,
		over + "\n": true, over + "\r\n": true, over: true, over + "\r": true, "a\n" + over + "\nb": true,
		strings.Repeat("y", 5*limit) + "\n": true, strings.Repeat("y", 5*limit): true,
	} {
		_, err := readLines(strings.NewReader(in), limit)
		if got := errors.Is(err, ErrLineTooLong); got != tooLong {
			t.Errorf("%d bytes: err = %v, want too long %v", len(in), err, tooLong)
		}
	}
}

// The reader holds one buffer of the limit's size, whatever the input: a long line is refused, not collected.
func TestLineReaderKeepsOneBuffer(t *testing.T) {
	lr := newLineReader(1 << 10)
	size := lr.br.Size()
	lr.reset(strings.NewReader(strings.Repeat("z", 1<<20)))
	if _, err := lr.next(t.Context()); !errors.Is(err, ErrLineTooLong) {
		t.Fatalf("err = %v", err)
	}
	if lr.br.Size() != size || size > 1<<10+2 {
		t.Fatalf("buffer of %d bytes, then %d", size, lr.br.Size())
	}
}

func TestLineReaderPassesReadErrorsOn(t *testing.T) {
	boom := errors.New("boom")
	_, err := readLines(io.MultiReader(strings.NewReader("a\nb"), iotest.ErrReader(boom)), 16)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the read error", err)
	}
}

// FuzzLineReader compares the reader with a plain split (ADR-0023): the same lines until the first one over the
// limit, which is ErrLineTooLong.
func FuzzLineReader(f *testing.F) {
	for _, s := range []string{"", "a\nb", "a\r\nb\r\n", "\n \t\n", "0123456789\n0123456789a\n", "a\r\r\n", "\r", " \r \n", "\v\n"} {
		f.Add(s, 10)
	}
	f.Fuzz(func(t *testing.T, in string, maxLine int) {
		if maxLine < 1 || maxLine > 1<<12 {
			return
		}
		var want []string
		tooLong := false
		for _, line := range strings.Split(in, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if len(line) > maxLine {
				tooLong = true
				break
			}
			if strings.Trim(line, " \t\r") != "" {
				want = append(want, line)
			}
		}
		got, err := readLines(iotest.HalfReader(strings.NewReader(in)), maxLine)
		if tooLong != errors.Is(err, ErrLineTooLong) || (!tooLong && err != nil) || !slices.Equal(got, want) {
			t.Fatalf("%q (max %d): %q, %v; want %q, too long %v", in, maxLine, got, err, want, tooLong)
		}
	})
}

// The limit is exact past the reader's own buffer too, and the lines around a long one are whole.
func TestLineReaderLongLines(t *testing.T) {
	const limit = 3 * lineBuffer
	for _, n := range []int{lineBuffer - 1, lineBuffer, lineBuffer + 1, 2 * lineBuffer, limit} {
		long := strings.Repeat("x", n)
		for _, end := range []string{"\n", "\r\n"} {
			got, err := readLines(strings.NewReader("a"+end+long+end+"b"+end+long), limit)
			if err != nil || !slices.Equal(got, []string{"a", long, "b", long}) {
				t.Errorf("%d bytes and %q: %d lines, %v", n, end, len(got), err)
			}
		}
	}
	for _, end := range []string{"", "\n", "\r", "\r\n"} {
		if _, err := readLines(strings.NewReader(strings.Repeat("x", limit+1)+end), limit); !errors.Is(err, ErrLineTooLong) {
			t.Errorf("over the limit with %q: %v, want ErrLineTooLong", end, err)
		}
	}
	broken := errors.New("broken")
	in := io.MultiReader(strings.NewReader(strings.Repeat("x", 2*lineBuffer)), iotest.ErrReader(broken))
	if _, err := readLines(in, limit); !errors.Is(err, broken) {
		t.Errorf("a read error in a long line: %v", err)
	}
}

// A high limit costs nothing until a line needs it: a backup's is 32 MiB (ADR-0019).
func TestLineReaderMemory(t *testing.T) {
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := readLines(strings.NewReader("a\nb\n"), 32<<20); err != nil {
				b.Fatal(err)
			}
		}
	})
	if got := r.AllocedBytesPerOp(); got > 2*lineBuffer {
		t.Errorf("two short lines took %d bytes, want at most %d", got, 2*lineBuffer)
	}
}
