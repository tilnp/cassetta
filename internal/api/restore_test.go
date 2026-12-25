package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/backup"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// fakeRestores reads the upload and answers with what it is told.
type fakeRestores struct {
	last    backup.Restore
	err     error
	got     string // the upload
	confirm backup.Confirmations
	starts  int
}

func (f *fakeRestores) Start(_ context.Context, body io.Reader, c backup.Confirmations) (backup.Restore, error) {
	f.starts++
	f.confirm = c
	b, err := io.ReadAll(body)
	f.got = string(b)
	if err != nil {
		return backup.Restore{}, err
	}
	return f.last, f.err
}

func (f *fakeRestores) Restore(context.Context) (backup.Restore, error) { return f.last, f.err }

func restoreReq(t *testing.T, query, body string) *http.Request {
	t.Helper()
	r := asAdminReq(newReq(t, http.MethodPost, "/api/restore"+query, strings.NewReader(body)))
	r.Header.Set(api.CSRFHeader, "1")
	r.Header.Set("Content-Type", "application/zip")
	return r
}

func TestStartRestore(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	f := &fakeRestores{last: backup.Restore{Status: backup.StatusRunning, Total: 9, BackupTime: at, StartedAt: at.Add(time.Minute)}}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Restores: f})
	want := `{"status":"running","total":9,"listens":0,"backupTime":"2023-11-14T22:13:20Z","startedAt":"2023-11-14T22:14:20Z",` +
		`"finishedAt":null,"error":null}`
	for query, confirm := range map[string]backup.Confirmations{
		"":                     {},
		"?confirmReplace=true": {Replace: true},
		"?confirmReplace=true&confirmUsernameMismatch=true":  {Replace: true, UsernameMismatch: true},
		"?confirmReplace=false&confirmUsernameMismatch=true": {UsernameMismatch: true},
	} {
		r := restoreReq(t, query, "PK zip")
		rec := serve(t, h, r)
		if rec.Code != http.StatusAccepted || rec.Header().Get("Location") != "/api/restore" || !sameJSON(t, rec.Body.String(), want) {
			t.Fatalf("%q: %d %v %s", query, rec.Code, rec.Header(), rec.Body)
		}
		validateResponse(t, r, rec)
		if f.got != "PK zip" || f.confirm != confirm {
			t.Errorf("%q: the service got %q, %+v", query, f.got, f.confirm)
		}
	}
}

// TestRestoreRefusedBeforeTheService: who may not, and a body that isn't an upload.
func TestRestoreRefusedBeforeTheService(t *testing.T) {
	f := &fakeRestores{}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Restores: f})
	guest := newReq(t, http.MethodPost, "/api/restore?confirmReplace=true", strings.NewReader("PK"))
	guest.Header.Set(api.CSRFHeader, "1")
	guest.Header.Set("Content-Type", "application/zip")
	noCSRF := restoreReq(t, "?confirmReplace=true", "PK")
	noCSRF.Header.Del(api.CSRFHeader)
	tooLarge := restoreReq(t, "?confirmReplace=true", "PK")
	tooLarge.ContentLength = backupfile.DefaultLimits().MaxZipBytes + 1
	for name, tc := range map[string]struct {
		r    *http.Request
		want int
	}{
		"a guest":          {guest, 401},
		"no CSRF header":   {noCSRF, 403},
		"not a zip":        {with(restoreReq(t, "?confirmReplace=true", "{}"), "Content-Type", "application/json"), 415},
		"over the cap":     {tooLarge, 413},
		"a bad confirming": {restoreReq(t, "?confirmReplace=yes", "PK"), 400},
		"a guest's GET":    {newReq(t, http.MethodGet, "/api/restore", nil), 401},
	} {
		rec := serve(t, h, tc.r)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	if f.starts != 0 {
		t.Errorf("the service was asked %d times", f.starts)
	}
}

// TestUploadsShareOneCap: one cap bounds every streamed body, so it must be each service's.
func TestUploadsShareOneCap(t *testing.T) {
	if got := backupfile.DefaultLimits().MaxZipBytes; got != importexport.DefaultMaxUploadBytes {
		t.Errorf("a backup may have %d bytes, an upload %d", got, int64(importexport.DefaultMaxUploadBytes))
	}
}

// TestRestoreRefusals: what the admin can act on is of a problem type of its own.
func TestRestoreRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
	}{
		"backup-too-new": {&errs.ValidationError{Type: errs.ProblemBackupTooNew, Fields: []errs.FieldError{{Rule: "version"}}}, 400},
		"username-mismatch": {&errs.ValidationError{
			Type: errs.ProblemUsernameMismatch, Fields: []errs.FieldError{{Path: "confirmUsernameMismatch", Rule: "usernameMismatch"}},
		}, 400},
		"not-enough-space": {errs.ErrNotEnoughSpace, 409},
		"job-running":      {errs.ErrBusy, 409},
		"account-changed":  {errs.ErrAccountChanged, 409},
	} {
		h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Restores: &fakeRestores{err: tc.err}})
		r := restoreReq(t, "?confirmReplace=true", "PK")
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		var p problemBody
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if rec.Code != tc.status || p.Type != problemURI(name) {
			t.Errorf("%s: %d %s, want %d of its own type", name, rec.Code, rec.Body, tc.status)
		}
	}
}

func TestGetRestore(t *testing.T) {
	at := time.Unix(1_700_000_000, 0)
	const times = `"backupTime":"2023-11-14T22:13:20Z","startedAt":"2023-11-14T22:13:20Z"`
	failed := func(class string) backup.Restore {
		return backup.Restore{Status: backup.StatusFailed, Total: 9, Listens: 3, BackupTime: at, StartedAt: at, FinishedAt: at, Error: class}
	}
	failedJSON := func(class string) string {
		return `{"status":"failed","total":9,"listens":3,` + times + `,"finishedAt":"2023-11-14T22:13:20Z","error":"` + class + `"}`
	}
	for name, tc := range map[string]struct {
		last backup.Restore
		want string
	}{
		"none": {
			backup.Restore{Status: backup.StatusNone},
			`{"status":"none","total":0,"listens":0,"backupTime":null,"startedAt":null,"finishedAt":null,"error":null}`,
		},
		"ok": {
			backup.Restore{Status: backup.StatusOK, Total: 9, Listens: 9, BackupTime: at, StartedAt: at, FinishedAt: at},
			`{"status":"ok","total":9,"listens":9,` + times + `,"finishedAt":"2023-11-14T22:13:20Z","error":null}`,
		},
		"invalid":     {failed(backup.ClassInvalidBackup), failedJSON("invalidBackup")},
		"too large":   {failed(backup.ClassTooLarge), failedJSON("tooLarge")},
		"space":       {failed(backup.ClassNotEnoughSpace), failedJSON("notEnoughSpace")},
		"account":     {failed(backup.ClassAccountChanged), failedJSON("accountChanged")},
		"interrupted": {failed(backup.ClassInterrupted), failedJSON("interrupted")},
		"internal":    {failed(backup.ClassInternal), failedJSON("internal")},
		"unknown":     {failed("from_a_later_version"), failedJSON("internal")},
	} {
		h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Restores: &fakeRestores{last: tc.last}})
		r := asAdminReq(newReq(t, http.MethodGet, "/api/restore", nil))
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		if rec.Code != http.StatusOK || !sameJSON(t, rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s\nwant %s", name, rec.Code, rec.Body, tc.want)
		}
	}
}
