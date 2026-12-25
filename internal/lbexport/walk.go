package lbexport

import "context"

// Walk calls fn with every non-blank line of the listen entries (listens/**/*.jsonl), in archive order, in one pass
// bounded by the limits: uncompressed bytes per entry and in total, and the line length. A line is valid only
// during its call. Walk stops at the first error: fn's, ctx's, or one of ErrTooLarge, ErrLineTooLong, ErrNested
// and ErrArchive; a read error of the upload is returned as such (safezip). Each call is a pass of its own.
func (a *Archive) Walk(ctx context.Context, fn func(line []byte) error) error {
	p := a.zip.NewPass()
	for _, f := range a.listens {
		if err := p.EachLine(ctx, f, fn); err != nil {
			return a.zip.Blame(err)
		}
	}
	return ctx.Err()
}
