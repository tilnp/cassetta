package api

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/routers"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// Upload limits (ADR-0018). The cap defaults to the import service's (importexport.DefaultMaxUploadBytes).
const (
	UploadIdleTimeout = ReadTimeout // the longest wait for the next bytes of an upload
	UploadTimeout     = time.Hour   // the longest an upload may take in all: it holds the upload guard meanwhile
	// UploadCheckTimeout is the time after the body for the service's checks and its wait for a busy job lock; the
	// answer then has WriteTimeout.
	UploadCheckTimeout = importexport.DefaultLockWait + time.Minute
)

// streamedOperations take their body as a stream, never buffered: StrictJSON skips them and the validator checks
// their media type but not their body, which kin-openapi would read whole (and a zip, decompress in memory).
var streamedOperations = map[string]bool{"POST /api/imports": true}

// uploadLimits bound a streamed body.
type uploadLimits struct {
	max   int64         // bytes
	idle  time.Duration // between two reads
	total time.Duration // from the first read
	check time.Duration // after the body: the service's checks and its wait for the job lock
}

// streamed reports whether route's operation takes its body as a stream.
func streamed(route *routers.Route) bool { return streamedOperations[route.Method+" "+route.Path] }

// streamUploads hands the request of a streamed operation to direct (the validator, without StrictJSON), its body
// capped (a declared length over the cap: 413 before anything is read) and kept alive by uploadBody.
func streamUploads(v *Validator, l uploadLimits, ew *ErrorWriter, direct http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, _, ok := v.FindRoute(r)
			if !ok || !streamed(route) {
				next.ServeHTTP(w, r)
				return
			}
			if r.ContentLength > l.max {
				ew.Write(w, r, errs.ErrTooLarge)
				return
			}
			r.Body, r.GetBody = newUploadBody(w, r.Body, l), nil
			direct.ServeHTTP(w, r)
		})
	}
}

// unreadLinger is how long the server goes on reading the rest of a body after it has refused it: long enough for the
// client to get the answer before the connection is cut, as net/http's own pause before such a cut.
const unreadLinger = 500 * time.Millisecond

// closeUnread ends the connection of a body that was refused before its end, instead of waiting for the rest. It marks
// that of a streamed operation to be closed after the answer until its body has been read to its end (uploadBody takes
// the mark back then): to keep the connection, net/http would wait for the rest before it sends a header, up to the read
// deadline if the client stalls. And once any answer closes the connection (a JSON body over its cap does too), the
// read deadline moves to unreadLinger from now: net/http still reads up to 256 KiB of the rest after the answer, which
// would hold a shutdown up. It wraps the gate.
func closeUnread(v *Validator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if route, _, ok := v.FindRoute(r); ok && streamed(route) {
				w.Header().Set("Connection", "close")
			}
			defer func() {
				if w.Header().Get("Connection") == "close" {
					_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(unreadLinger))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// checkMediaType refuses (415) a streamed body whose Content-Type is not one the operation declares.
func checkMediaType(r *http.Request, route *routers.Route) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	body := route.Operation.RequestBody
	if err != nil || body == nil || body.Value == nil || body.Value.Content[mt] == nil {
		return errs.ErrUnsupported
	}
	return nil
}

// errUploadTimeout is an upload that took longer than its limit in all. It is a deadline error, as the connection's
// is when the limit ends a read: the service tells it from a client's hang-up by that (net/http cancels the
// request's context for both).
var errUploadTimeout = fmt.Errorf("api: the upload took longer than its limit: %w", os.ErrDeadlineExceeded)

// uploadBody is a streamed body: capped (past the cap a read fails with errs.ErrTooLarge), and alive past the
// server's fixed timeouts while it moves. Before each read the connection's read deadline is set to the idle
// timeout from now, never past the upload's absolute end, and its write deadline to WriteTimeout after that. When
// the body ends, the write deadline moves once more, to cover the service's checks and its wait for the job lock
// (check), then the answer. net/http clears the read deadline itself then: its read after the body only watches for
// the client going away.
type uploadBody struct {
	body   io.ReadCloser
	rc     *http.ResponseController
	header http.Header // the answer's
	idle   time.Duration
	check  time.Duration
	end    time.Time

	mu          sync.Mutex // never held during a read; guards what follows and the read deadline
	done        bool       // the body has ended
	interrupted bool
}

func newUploadBody(w http.ResponseWriter, body io.ReadCloser, l uploadLimits) *uploadBody {
	return &uploadBody{
		body: http.MaxBytesReader(w, body, l.max), rc: http.NewResponseController(w), header: w.Header(),
		idle: l.idle, check: l.check, end: time.Now().Add(l.total),
	}
}

func (u *uploadBody) Read(p []byte) (int, error) {
	if err := u.extend(); err != nil {
		return 0, err
	}
	n, err := u.body.Read(p)
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		return n, fmt.Errorf("api: the upload is over its cap: %w", errs.ErrTooLarge)
	}
	if errors.Is(err, io.EOF) {
		u.mu.Lock()
		defer u.mu.Unlock()
		u.done = true
		u.header.Del("Connection") // nothing is left unread (closeUnread)
		_ = u.rc.SetWriteDeadline(time.Now().Add(u.check + WriteTimeout))
	}
	return n, err
}

// extend moves the connection's deadlines before a read, or says why there is none.
func (u *uploadBody) extend() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := time.Now()
	switch {
	case u.done:
		return io.EOF
	case u.interrupted, !now.Before(u.end):
		return errUploadTimeout
	}
	deadline := now.Add(u.idle)
	if deadline.After(u.end) {
		deadline = u.end
	}
	// A writer without deadlines (a test's recorder) keeps the server's own timeouts.
	_ = u.rc.SetReadDeadline(deadline)
	_ = u.rc.SetWriteDeadline(deadline.Add(WriteTimeout))
	return nil
}

// Interrupt ends the upload from another goroutine: a read that waits for the client fails at once, as one past its
// deadline, and so does every later one. A body that has ended stays as it is: the connection's read deadline belongs to
// net/http by then. Only until the handler returns.
func (u *uploadBody) Interrupt() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.done {
		return
	}
	u.interrupted = true
	_ = u.rc.SetReadDeadline(time.Now())
}

func (u *uploadBody) Close() error { return u.body.Close() }
