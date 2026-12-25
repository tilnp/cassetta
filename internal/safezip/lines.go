package safezip

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
)

// ErrLineTooLong means a JSONL line longer than the limit (ADR-0018). It fails the read: no real file has
// one (the longest line seen in a ListenBrainz export is 2,754 bytes).
var ErrLineTooLong = errors.New("safezip: a line over the length limit")

// lineReader splits JSONL into lines, with memory for the longest one so far: a line is at most maxLine bytes without its line break
// (\n, or \r\n), else ErrLineTooLong. Blank lines (only spaces, tabs and CRs: JSON whitespace) are skipped. It is
// reused for every entry of a pass, so its buffers are too.
type lineReader struct {
	br      *bufio.Reader
	long    []byte // a line that is longer than br's buffer
	maxLine int
	lines   int // lines read since the context was checked, blank ones included
	read    int // their bytes
}

// cancelEvery and cancelBytes are how many lines, blank ones included, and how many bytes of them are read at most between
// checks of the context: a line of the longest length can take as long to decode as thousands of others.
const (
	cancelEvery = 256
	cancelBytes = 256 << 10
)

// lineBuffer is the size of the reader's own buffer: far more than any real line.
const lineBuffer = 64 << 10

func newLineReader(maxLine int) *lineReader {
	return &lineReader{br: bufio.NewReaderSize(nil, min(maxLine+2, lineBuffer)), maxLine: maxLine}
}

// reset reads from r next.
func (l *lineReader) reset(r io.Reader) { l.br.Reset(r) }

// next returns the next non-blank line without its line break, or io.EOF after the last one. The line is valid
// until the next call. Every cancelEvery lines or cancelBytes bytes read, blank lines included, it returns ctx's error
// if it has one.
func (l *lineReader) next(ctx context.Context) ([]byte, error) {
	for {
		if l.lines++; l.lines >= cancelEvery || l.read >= cancelBytes {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			l.lines, l.read = 0, 0
		}
		raw, err := l.raw()
		l.read += len(raw)
		switch {
		case err != nil && !errors.Is(err, io.EOF):
			return nil, err
		case err != nil && len(raw) == 0:
			return nil, io.EOF
		}
		line := bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r"))
		if len(line) > l.maxLine {
			return nil, ErrLineTooLong
		}
		if len(bytes.Trim(line, " \t\r")) == 0 { // JSON whitespace only (RFC 8259): nothing to decode
			if err != nil {
				return nil, io.EOF
			}
			continue
		}
		return line, nil // after a last line without a \n, the next call gets io.EOF
	}
}

// raw returns the next line with its line break; without one only together with an error, as bufio.Reader.ReadSlice. It gives up with
// ErrLineTooLong once a line can't be within the limit, its \r\n included.
func (l *lineReader) raw() ([]byte, error) {
	part, err := l.br.ReadSlice('\n')
	if !errors.Is(err, bufio.ErrBufferFull) {
		return part, err
	}
	l.long = l.long[:0]
	for {
		if len(l.long)+len(part) > l.maxLine+2 {
			return nil, ErrLineTooLong
		}
		l.long = append(l.long, part...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return l.long, err
		}
		part, err = l.br.ReadSlice('\n')
	}
}

// EachLine calls fn with every non-blank line of an entry, within the limits: uncompressed bytes per entry and in the pass,
// and the line length. A line is valid only during its call. It stops at the first error: fn's, ctx's, or one of
// ErrTooLarge, ErrLineTooLong, ErrNested and ErrArchive.
func (p *Pass) EachLine(ctx context.Context, f *zip.File, fn func(line []byte) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rc, err := p.Open(f)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	if p.lines == nil {
		p.lines = newLineReader(p.limits.MaxLineBytes)
	}
	p.lines.reset(rc)
	head, err := p.lines.br.Peek(len(magic))
	if err != nil && !errors.Is(err, io.EOF) { // a shorter entry is no zip
		return err
	}
	if HasMagic(head) {
		return ErrNested
	}
	for {
		line, err := p.lines.next(ctx)
		if errors.Is(err, io.EOF) {
			return ctx.Err() // canceled during the last lines: the caller must not take the entry as complete
		}
		if err != nil {
			return err
		}
		if err := fn(line); err != nil {
			return err
		}
	}
}
