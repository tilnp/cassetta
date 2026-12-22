package lbexport

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
)

// ErrNested means a listen entry that holds a zip archive. Nested archives are never opened (ADR-0018). It is an
// ErrArchive too.
var ErrNested = fmt.Errorf("%w: a nested archive", ErrArchive)

// cancelEvery and cancelBytes are how many lines, blank ones included, and how many bytes of them Walk reads at most
// between checks of its context: a line of the longest length can take as long to decode as thousands of others.
const (
	cancelEvery = 256
	cancelBytes = 256 << 10
)

// Walk calls fn with every non-blank line of the listen entries (listens/**/*.jsonl), in archive order, in one pass
// bounded by the limits: uncompressed bytes per entry and in total, and the line length. A line is valid only
// during its call. Walk stops at the first error: fn's, ctx's, or one of ErrTooLarge, ErrLineTooLong, ErrNested
// and ErrArchive; a read error of the upload is returned as such (see source). Each call is a pass of its own.
func (a *Archive) Walk(ctx context.Context, fn func(line []byte) error) error {
	return a.src.blame(a.walk(ctx, fn))
}

func (a *Archive) walk(ctx context.Context, fn func(line []byte) error) error {
	p := a.newPass()
	lr := newLineReader(a.limits.MaxLineBytes)
	for _, f := range a.listens {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.walkEntry(ctx, f, lr, fn); err != nil {
			return err
		}
	}
	return ctx.Err() // canceled during the last lines: the caller must not take the walk as complete
}

func (p *pass) walkEntry(ctx context.Context, f *zip.File, lr *lineReader, fn func([]byte) error) error {
	rc, err := p.open(f)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	lr.reset(rc)
	head, err := lr.br.Peek(len(magic))
	if err != nil && !errors.Is(err, io.EOF) { // a shorter entry is no zip
		return err
	}
	if HasMagic(head) {
		return ErrNested
	}
	for {
		line, err := lr.next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := fn(line); err != nil {
			return err
		}
	}
}
