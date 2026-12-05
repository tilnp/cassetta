package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/errs"
)

// MaxBodyBytes caps every request body. A route that streams large uploads (M5) gets its own limit.
const MaxBodyBytes int64 = 1 << 20

// StrictJSON reads each request body under a cap (over it: 413) and, for JSON, requires exactly one valid value
// (invalid: 400 "parse"; anything after it: 400 "trailingData"). The body is then handed on unchanged. Unknown fields
// are rejected by request validation: every request-body object schema sets additionalProperties: false (ADR-0020).
func StrictJSON(limit int64, ew *ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body == nil || r.Body == http.NoBody {
				next.ServeHTTP(w, r)
				return
			}
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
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

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mt == "application/json" || strings.HasSuffix(mt, "+json"))
}

// checkSingleJSONValue returns "" for exactly one JSON value (whitespace around it allowed), else the failed rule.
func checkSingleJSONValue(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	var v json.RawMessage
	if err := dec.Decode(&v); err != nil {
		return "parse"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "trailingData"
	}
	return ""
}
