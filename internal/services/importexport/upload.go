package importexport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/lbexport"
)

// tempPattern names an upload in TmpDir; CleanUp removes what matches it at startup.
const tempPattern = "import-*.zip"

// Fixed validation errors: they name the rule, never the upload.
var (
	errNotZip  = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "zip"}}}
	errBadRead = &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "read"}}}
)

// receive streams the upload to a new file in TmpDir (0600, the directory 0700) and returns it open for reading,
// with its size. The magic bytes are checked first, so nothing that isn't a zip is written (ADR-0018); then at
// most MaxUploadBytes are accepted in all (errs.ErrTooLarge past it, also when the body's own cap says so). The
// body is never held in memory. On any failure no file is left.
func (s *Service) receive(ctx context.Context, body io.Reader) (_ *os.File, size int64, err error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(body, head); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, 0, errNotZip // shorter than the magic bytes
		}
		return nil, 0, readError(ctx, err)
	}
	if !lbexport.HasMagic(head) {
		return nil, 0, errNotZip
	}
	if err := os.MkdirAll(s.opts.TmpDir, 0o700); err != nil {
		return nil, 0, fmt.Errorf("importexport: create the temp directory: %w", err)
	}
	f, err := os.CreateTemp(s.opts.TmpDir, tempPattern)
	if err != nil {
		return nil, 0, fmt.Errorf("importexport: create the temp file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := f.Write(head); err != nil {
		return nil, 0, fmt.Errorf("importexport: write the temp file: %w", err)
	}
	// One byte past the cap tells an upload at the cap from one over it.
	n, err := io.Copy(onlyWriter{f}, io.LimitReader(onlyReader{body}, s.opts.MaxUploadBytes-int64(len(head))+1))
	size = int64(len(head)) + n
	switch {
	case errors.Is(err, errs.ErrTooLarge), err == nil && size > s.opts.MaxUploadBytes:
		return nil, 0, fmt.Errorf("importexport: the upload is over its cap: %w", errs.ErrTooLarge)
	case errors.Is(err, errWrite):
		return nil, 0, fmt.Errorf("importexport: write the temp file: %w", err)
	case err != nil:
		return nil, 0, readError(ctx, err)
	}
	return f, size, nil
}

// readError is a body that couldn't be read: a 400, unless the client hung up, which its request's canceled context
// says (ADR-0025). A read past its deadline (the api's idle or absolute upload timeout) is a 400 even then: net/http
// cancels the context for it too, but the client is still there to be told. The read error itself is dropped: its
// text may hold anything.
func readError(ctx context.Context, err error) error {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return errBadRead
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("importexport: the upload stopped: %w", ctxErr)
	}
	return errBadRead
}

// errWrite marks a failed write to the temp file, so io.Copy's error tells the file from the body.
var errWrite = errors.New("importexport: write failed")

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
