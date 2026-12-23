package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// MaxBodyBytes caps every request body but a streamed upload's, which has its own cap (streamUploads).
const MaxBodyBytes int64 = 1 << 20

// StrictJSON reads each request body under a cap (over it: 413) and, for JSON, requires exactly one valid value
// (invalid: 400 "parse"; anything after it: 400 "trailingData"). The body is then handed on unchanged. Unknown fields
// are rejected by request validation: every request-body object schema sets additionalProperties: false (ADR-0020).
// Once stopping is done (the server is shutting down), a body still being received is a 503 at once.
func StrictJSON(stopping context.Context, limit int64, ew *ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil || r.Body == http.NoBody {
				next.ServeHTTP(w, r)
				return
			}
			data, err := readBody(stopping, w, r.Body, limit)
			if errors.Is(err, errs.ErrUnavailable) {
				ew.Write(w, r, err)
				return
			}
			if err != nil {
				var mbe *http.MaxBytesError
				if errors.As(err, &mbe) {
					ew.Write(w, r, errs.ErrTooLarge)
					return
				}
				ew.Write(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: "read"}}})
				return
			}
			if len(data) > 0 && isJSON(r.Header.Get("Content-Type")) {
				if rule := checkSingleJSONValue(data); rule != "" {
					ew.Write(w, r, &errs.ValidationError{Fields: []errs.FieldError{{Path: "", Rule: rule}}})
					return
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			r.ContentLength = int64(len(data))
			r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
			next.ServeHTTP(w, r)
		})
	}
}

// readBody reads body, at most limit bytes of it. When stopping is done before the body has ended, the read ends at once,
// as one past the connection's read deadline, whether the client stalls or keeps sending, and the error is
// errs.ErrUnavailable: no client holds a shutdown up (ADR-0020). So is that of a body that ends at that very moment: the
// deadline may already have looked like a hang-up to net/http, which watches the connection from the body's end on.
func readBody(stopping context.Context, w http.ResponseWriter, body io.ReadCloser, limit int64) ([]byte, error) {
	interrupted := make(chan struct{})
	stop := context.AfterFunc(stopping, func() {
		defer close(interrupted)
		_ = http.NewResponseController(w).SetReadDeadline(time.Now())
	})
	data, err := io.ReadAll(http.MaxBytesReader(w, body, limit))
	if !stop() {
		<-interrupted // it must not touch the connection after the handler
		return nil, fmt.Errorf("api: shutting down: %w", errs.ErrUnavailable)
	}
	// net/http counts the time to answer from the end of the headers: a slow body would have used it up. A writer without
	// deadlines (a test's recorder) has none to move.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(WriteTimeout))
	return data, err
}

// isJSON reports whether a body with this Content-Type is checked as JSON: whenever a validator or decoder could
// read it as JSON. kin-openapi lowercases and trims the header and cuts it at ';' without parsing the parameters, so
// a parameter mime.ParseMediaType refuses must not skip the check; a body without a Content-Type is checked too.
func isJSON(contentType string) bool {
	base, _, _ := strings.Cut(contentType, ";")
	base = strings.TrimSpace(base)
	if base == "" {
		return true
	}
	for i := 0; i+len("json") <= len(base); i++ { // "json" anywhere, in any case
		if strings.EqualFold(base[i:i+len("json")], "json") {
			return true
		}
	}
	return false
}

// checkSingleJSONValue returns "" for exactly one JSON value (whitespace around it allowed), else the failed rule.
// The text must be UTF-8 (RFC 8259 section 8.1) without an escaped lone surrogate (RFC 7493 section 2.1): the decoder
// would turn either into U+FFFD, and a handler would store a string nobody sent.
func checkSingleJSONValue(data []byte) string {
	if !utf8.Valid(data) {
		return "parse"
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var v json.RawMessage
	if err := dec.Decode(&v); err != nil {
		return "parse"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "trailingData"
	}
	if loneSurrogate(data) {
		return "parse"
	}
	return ""
}

// loneSurrogate reports whether a string in data, one well-formed JSON value, escapes a UTF-16 surrogate that isn't
// half of a pair (a high one followed by a low one).
func loneSurrogate(data []byte) bool {
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case !inString:
			inString = c == '"'
		case c == '"':
			inString = false
		case c != '\\':
		case data[i+1] != 'u': // a one-character escape; well-formed, so one follows
			i++
		default: // \uXXXX: i moves to its last digit
			r := hex4(data[i+2 : i+6])
			i += 5
			if r >= 0xDC00 && r <= 0xDFFF {
				return true
			}
			if r >= 0xD800 && r <= 0xDBFF {
				if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
					return true
				}
				if lo := hex4(data[i+3 : i+7]); lo < 0xDC00 || lo > 0xDFFF {
					return true
				}
				i += 6
			}
		}
	}
	return false
}

// hex4 is the value of four hex digits (a well-formed escape's).
func hex4(b []byte) rune {
	var r rune
	for _, c := range b {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			r |= rune(c - 'A' + 10)
		}
	}
	return r
}
