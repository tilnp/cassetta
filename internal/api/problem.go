package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// problem is an RFC 9457 problem details body (ADR-0004, ADR-0025).
type problem struct {
	Type      string           `json:"type"`
	Title     string           `json:"title"`
	Status    int              `json:"status"`
	Detail    string           `json:"detail"`
	RequestID string           `json:"requestId"`
	Errors    []fieldErrorJSON `json:"errors,omitempty"`
}

type fieldErrorJSON struct {
	Path string `json:"path"`
	Rule string `json:"rule"`
}

// generic holds the one fixed title and detail per status. A 5xx outside this table is sent as a 500: adding one is
// a change to ADR-0025.
var generic = map[int]struct{ title, detail string }{
	400: {"Bad request", "The request is not valid."},
	401: {"Unauthorized", "Sign in to continue."},
	403: {"Forbidden", "This is not allowed."},
	404: {"Not found", "Nothing here."},
	405: {"Method not allowed", "This method is not allowed here."},
	409: {"Conflict", "The request conflicts with the current state; try again later."},
	413: {"Content too large", "The request body is too large."},
	415: {"Unsupported media type", "This content type is not accepted."},
	429: {"Too many requests", "Too many requests; try again later."},
	500: {"Something went wrong", "Something went wrong. Report the request id if it keeps happening."},
	503: {"Service temporarily unavailable", "The service is temporarily unavailable; try again later."},
}

// problemTypeBase is the URI of the problem types' list (docs/api/problems.md): a type's URI is it and the type's name.
const problemTypeBase = "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#"

// problemTypes holds the fixed title and detail of each problem type the api sends; a type not listed here is sent
// as the generic problem of its status. Each is documented in docs/api/problems.md.
var problemTypes = map[errs.ProblemType]struct{ title, detail string }{
	errs.ProblemUsernameMismatch: {
		"Username mismatch",
		"The file is of another ListenBrainz user than the account's. Upload it again with " +
			"confirmUsernameMismatch=true to use it anyway.",
	},
	errs.ProblemJobRunning: {
		"Another job is running",
		"An upload, an import, a restore, a sync, a timezone change or the work after a start is running. " +
			"Try again when it ends.",
	},
	errs.ProblemSetupRequired: {
		"Setup required",
		"No ListenBrainz account is set up yet. Finish the setup first.",
	},
	errs.ProblemAccountChanged: {
		"Account changed",
		"The ListenBrainz account changed during the upload. Nothing else was changed; upload the file again.",
	},
	errs.ProblemBackupTooNew: {
		"Backup too new",
		"The backup was made by a newer version of Cassetta. Nothing was changed; update Cassetta, then restore the backup.",
	},
	errs.ProblemNotEnoughSpace: {
		"Not enough disk space",
		"The disk has too little free space for the restore. Nothing was changed; free some space, then try again.",
	},
}

// problemTypeOf is the problem type of a typed error; empty for the generic problem of its status.
func problemTypeOf(err error) errs.ProblemType {
	var ve *errs.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Type
	case errors.Is(err, errs.ErrBusy):
		return errs.ProblemJobRunning
	case errors.Is(err, errs.ErrSetupRequired):
		return errs.ProblemSetupRequired
	case errors.Is(err, errs.ErrAccountChanged):
		return errs.ProblemAccountChanged
	case errors.Is(err, errs.ErrNotEnoughSpace):
		return errs.ProblemNotEnoughSpace
	default:
		return ""
	}
}

// ErrorWriter maps errors to problems in one place and logs the detail that the response leaves out.
type ErrorWriter struct {
	logger *slog.Logger
}

// NewErrorWriter returns an ErrorWriter. A nil logger discards the log lines.
func NewErrorWriter(logger *slog.Logger) *ErrorWriter {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &ErrorWriter{logger: logger}
}

// statusOf maps a typed error to its status; anything unknown is a 500.
func statusOf(err error) int {
	var ve *errs.ValidationError
	var rl *errs.RateLimitedError
	switch {
	case errors.As(err, &ve):
		return http.StatusBadRequest
	case errors.As(err, &rl):
		return http.StatusTooManyRequests
	case errors.Is(err, errs.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, errs.ErrConflict), errors.Is(err, errs.ErrBusy):
		return http.StatusConflict
	case errors.Is(err, errs.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, errs.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, errs.ErrTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, errs.ErrUnsupported):
		return http.StatusUnsupportedMediaType
	case errors.Is(err, errs.ErrUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// Write sends the problem for err. A 5xx logs the full error chain at error level; a 4xx logs it at debug level
// (its text may hold submitted values).
//
// If the response has already started (a body write failed, e.g. the client went away), nothing more can be sent:
// it logs "response write failed" at warn level instead of claiming a 500, and drops the connection as below.
//
// A client's hang-up is no server error (ADR-0025): when err is a cancellation and the request's own context was
// canceled (net/http does so when the client goes away), it logs the error at debug level and panics with
// http.ErrAbortHandler, so the access log says aborted=true at info level and net/http drops the connection. A
// cancellation with the request still live is the server's own and stays a 500.
func (ew *ErrorWriter) Write(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) && errors.Is(r.Context().Err(), context.Canceled) {
		ew.logger.LogAttrs(r.Context(), slog.LevelDebug, "request canceled by the client",
			slog.String("requestId", RequestIDFrom(r.Context())),
			slog.String("method", logMethod(r)),
			slog.String("err", logText(err)),
		)
		panic(http.ErrAbortHandler)
	}
	if responseStarted(w) {
		ew.logger.LogAttrs(r.Context(), slog.LevelWarn, "response write failed",
			slog.String("requestId", RequestIDFrom(r.Context())),
			slog.String("method", logMethod(r)),
			slog.String("err", logText(err)),
		)
		panic(http.ErrAbortHandler)
	}
	status := statusOf(err)
	level := slog.LevelDebug
	if status >= 500 {
		level = slog.LevelError
	}
	ew.logger.LogAttrs(r.Context(), level, "request failed",
		slog.String("requestId", RequestIDFrom(r.Context())),
		slog.String("method", logMethod(r)),
		slog.Int("status", status),
		slog.String("err", logText(err)),
	)

	p := newProblem(r, status)
	name := problemTypeOf(err)
	if pt, ok := problemTypes[name]; ok {
		p.Type, p.Title, p.Detail = problemTypeBase+string(name), pt.title, pt.detail
	}
	var ve *errs.ValidationError
	if errors.As(err, &ve) {
		for _, f := range ve.Fields[:min(len(ve.Fields), errs.MaxFields)] {
			p.Errors = append(p.Errors, fieldErrorJSON{Path: f.Path, Rule: f.Rule})
		}
	}
	var rl *errs.RateLimitedError
	if errors.As(err, &rl) {
		// At least 1: 0 invites a tight retry loop, and a negative value is invalid (RFC 9110).
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(rl.RetryAfter.Seconds())))))
	}
	writeProblem(w, p)
}

// WriteStatus sends the generic problem for a status. A status outside the table becomes a 500.
func (ew *ErrorWriter) WriteStatus(w http.ResponseWriter, r *http.Request, status int) {
	if responseStarted(w) {
		return
	}
	writeProblem(w, newProblem(r, status))
}

// logText is err's text without the addresses that Go puts into a network error: the client's is personal data (ADR-0020).
func logText(err error) string {
	text := err.Error()
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		text = strings.ReplaceAll(text, op.Error(), op.Op+" "+op.Net+": "+op.Err.Error())
	}
	return text
}

// responseStarted reports whether the headers have been sent.
func responseStarted(w http.ResponseWriter) bool { return sentStatus(w) != 0 }

// sentStatus is the status a statusWriter in w's Unwrap chain has sent, 0 if none.
func sentStatus(w http.ResponseWriter) int {
	for w != nil {
		if sw, ok := w.(*statusWriter); ok {
			return sw.status
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return 0
		}
		w = u.Unwrap()
	}
	return 0
}

func newProblem(r *http.Request, status int) problem {
	g, ok := generic[status]
	if !ok {
		status = http.StatusInternalServerError
		g = generic[status]
	}
	return problem{
		Type: "about:blank", Title: g.title, Status: status, Detail: g.detail,
		RequestID: RequestIDFrom(r.Context()),
	}
}

// representationHeaders describe the body a handler meant to send. A problem replaces that body, so writeProblem
// drops them: a 500 labelled gzip, or as an attachment, would not reach the client as a problem.
var representationHeaders = []string{
	"Content-Length", "Content-Encoding", "Content-Disposition", "Content-Range", "Content-Language",
	"Content-Location", "ETag", "Last-Modified", "Accept-Ranges", "Expires",
}

func writeProblem(w http.ResponseWriter, p problem) {
	h := w.Header()
	for _, k := range representationHeaders {
		h.Del(k)
	}
	h.Set("Content-Type", "application/problem+json")
	h.Set("Cache-Control", "no-store")
	if p.Status == http.StatusRequestEntityTooLarge {
		// The rest of the body is never read: closing beats net/http's wait for it (up to 256 KiB, until the read
		// deadline) to keep the connection. MaxBytesReader would ask for this, but only of net/http's own writer,
		// not a wrapped one.
		h.Set("Connection", "close")
	}
	var body bytes.Buffer
	_ = json.NewEncoder(&body).Encode(p) // strings and numbers: it can't fail
	// The length makes the answer complete once it is sent, also when closeUnread reads on before the handler returns.
	h.Set("Content-Length", strconv.Itoa(body.Len()))
	w.WriteHeader(p.Status)
	_, _ = w.Write(body.Bytes()) // the status is sent; a failed body write has no one left to tell
}
