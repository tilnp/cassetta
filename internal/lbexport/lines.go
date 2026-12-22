package lbexport

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
)

// ErrLineTooLong means a JSONL line longer than the limit (ADR-0018). It fails the import: no ListenBrainz export
// has one (the longest line seen is 2,754 bytes).
var ErrLineTooLong = errors.New("lbexport: a line over the length limit")

// lineReader splits JSONL into lines in one fixed buffer: a line is at most maxLine bytes without its line break
// (\n, or \r\n), else ErrLineTooLong. Blank lines (only spaces, tabs and CRs: JSON whitespace) are skipped. It is
// reused for every entry of a pass, so its buffer is allocated once.
type lineReader struct {
	br      *bufio.Reader
	maxLine int
	lines   int // lines read since the context was checked, blank ones included
	read    int // their bytes
}

func newLineReader(maxLine int) *lineReader {
	// Room for a line at the limit and its \r\n: a full buffer without a \n is over the limit.
	return &lineReader{br: bufio.NewReaderSize(nil, maxLine+2), maxLine: maxLine}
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
		raw, err := l.br.ReadSlice('\n')
		l.read += len(raw)
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			return nil, ErrLineTooLong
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
