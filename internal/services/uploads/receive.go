package uploads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/safezip"
)

// Fixed validation errors: they name the rule, never the upload.
var (
	ErrNotZip = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "zip"}}}
	// ErrBadArchive is a zip its reader refuses: malformed, truncated, unsafe or unsupported.
	ErrBadArchive = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "archive"}}}
	errBadRead    = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "read"}}}
)

// ErrUsernameMismatch is the upload of another ListenBrainz user than the account's, sent without the confirmation: a problem type of
// its own, which the client answers by sending it again with confirmUsernameMismatch (ADR-0006, ADR-0016).
var ErrUsernameMismatch = &errs.ValidationError{
	Type:   errs.ProblemUsernameMismatch,
	Fields: []errs.FieldError{{Path: "confirmUsernameMismatch", Rule: "usernameMismatch"}},
}

// Receive streams the upload to a new file in Dir (0600, the directory 0700) and returns it open for reading,
// with its size. The magic bytes are checked first, so nothing that isn't a zip is written (ADR-0018); then at
// most MaxBytes are accepted in all (errs.ErrTooLarge past it, also when the body's own cap says so). The
// body is never held in memory. Close ends it with errs.ErrUnavailable (see untilClose). On any failure no file is left.
func (in *Intake) Receive(ctx context.Context, body io.Reader) (_ *os.File, size int64, err error) {
	body, stop := in.untilClose(body)
	defer stop()
	// Not io.ReadFull: its io.ErrUnexpectedEOF for a complete body under 4 bytes is also net/http's for one cut off.
	head, err := io.ReadAll(io.LimitReader(body, 4))
	if err != nil {
		return nil, 0, readError(ctx, err)
	}
	if !safezip.HasMagic(head) { // a shorter body has none
		return nil, 0, ErrNotZip
	}
	if err := os.MkdirAll(in.opts.Dir, 0o700); err != nil {
		return nil, 0, fmt.Errorf("uploads: create the temp directory: %w", err)
	}
	f, err := os.CreateTemp(in.opts.Dir, in.opts.Pattern)
	if err != nil {
		return nil, 0, fmt.Errorf("uploads: create the temp file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := f.Write(head); err != nil {
		return nil, 0, fmt.Errorf("uploads: write the temp file: %w", err)
	}
	// One byte past the cap tells an upload at the cap from one over it.
	n, err := io.Copy(onlyWriter{f}, io.LimitReader(onlyReader{body}, in.opts.MaxBytes-int64(len(head))+1))
	size = int64(len(head)) + n
	switch {
	case errors.Is(err, errs.ErrTooLarge), err == nil && size > in.opts.MaxBytes:
		return nil, 0, fmt.Errorf("uploads: the upload is over its cap: %w", errs.ErrTooLarge)
	case errors.Is(err, errWrite):
		return nil, 0, fmt.Errorf("uploads: write the temp file: %w", err)
	case err != nil:
		return nil, 0, readError(ctx, err)
	}
	return f, size, nil
}

// readError is a body that couldn't be read: a 400, unless the client hung up, which its request's canceled context
// says (ADR-0025), or the intake is closing (errs.ErrUnavailable, a 503). A read past its deadline (the api's idle or absolute upload timeout) is a 400 even then: net/http
// cancels the context for it too, but the client is still there to be told. The read error itself is dropped: its
// text may hold anything.
func readError(ctx context.Context, err error) error {
	if errors.Is(err, errs.ErrUnavailable) {
		return err
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return errBadRead
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("uploads: the upload stopped: %w", ctxErr)
	}
	return errBadRead
}

// interruptible is a body whose waiting Read another goroutine can end, as the api's uploads are.
type interruptible interface{ Interrupt() }

// untilClose reads body until Close begins: from then on every read fails with errs.ErrUnavailable, also one that waits
// for the client if body is interruptible, so an upload of up to an hour never holds up a shutdown. The caller calls
// stop when it is done with body, which is not touched after that.
func (in *Intake) untilClose(body io.Reader) (r io.Reader, stop func()) {
	b, ok := body.(interruptible)
	if !ok {
		return closingReader{r: body, quit: in.quit}, func() {}
	}
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		select {
		case <-in.quit:
			b.Interrupt()
		case <-done:
			select {
			case <-in.quit: // both were ready: the body still has to be told, or its client holds the answer up
				b.Interrupt()
			default:
			}
		}
	}()
	return closingReader{r: body, quit: in.quit}, func() {
		close(done)
		<-ended
	}
}

// closingReader fails once quit is closed, whatever the read under way then gave.
type closingReader struct {
	r    io.Reader
	quit <-chan struct{}
}

func (c closingReader) Read(p []byte) (int, error) {
	if c.closing() {
		return 0, errClosing
	}
	n, err := c.r.Read(p)
	if err != nil && c.closing() {
		return n, errClosing
	}
	return n, err
}

func (c closingReader) closing() bool {
	select {
	case <-c.quit:
		return true
	default:
		return false
	}
}

var errClosing = fmt.Errorf("uploads: shutting down: %w", errs.ErrUnavailable)

// errWrite marks a failed write to the temp file, so io.Copy's error tells the file from the body.
var errWrite = errors.New("uploads: write failed")

// onlyWriter hides the file's ReadFrom, so io.Copy reads the body through its own buffer and every write error is
// the file's (marked errWrite).
type onlyWriter struct{ f *os.File }

func (w onlyWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	if err != nil {
		return n, errors.Join(errWrite, err)
	}
	return n, nil
}

// onlyReader hides the body's WriteTo.
type onlyReader struct{ r io.Reader }

func (r onlyReader) Read(p []byte) (int, error) { return r.r.Read(p) }
