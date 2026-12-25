package api_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
)

// fakeBackups downloads what write writes.
type fakeBackups struct {
	write func(ctx context.Context, w io.Writer) error
	can   error
	made  int
}

func (f *fakeBackups) Download(ctx context.Context, w io.Writer) error {
	f.made++
	return f.write(ctx, w)
}

func (f *fakeBackups) CanDownload(context.Context) error { return f.can }

func backupReq(t *testing.T, method string) *http.Request {
	t.Helper()
	return asAdminReq(newReq(t, method, "/api/backup", nil))
}

// TestGetBackup: a zip to save under a name with its time, never cached.
func TestGetBackup(t *testing.T) {
	f := &fakeBackups{write: func(_ context.Context, w io.Writer) error { _, err := io.WriteString(w, "PK zip"); return err }}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Backups: f})
	r := backupReq(t, http.MethodGet)
	rec := serve(t, h, r)
	if rec.Code != http.StatusOK || rec.Body.String() != "PK zip" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
	validateResponse(t, r, rec)
	head := rec.Header()
	if head.Get("Content-Type") != "application/zip" || head.Get("Cache-Control") != "no-store" ||
		!regexp.MustCompile(`^attachment; filename="cassetta-backup-\d{4}-\d\d-\d\d-\d{6}\.zip"$`).MatchString(head.Get("Content-Disposition")) {
		t.Errorf("headers %v", head)
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/api/backup", nil)); rec.Code != http.StatusUnauthorized || f.made != 1 {
		t.Errorf("a guest: %d, %d backups made; want 401 and 1", rec.Code, f.made)
	}
}

// TestHeadBackupMakesNone: HEAD says whether a download would start, and reads nothing.
func TestHeadBackupMakesNone(t *testing.T) {
	f := &fakeBackups{}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Backups: f})
	if rec := serve(t, h, backupReq(t, http.MethodHead)); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("HEAD: %d %v, want 200", rec.Code, rec.Header())
	}
	f.can = errs.ErrConflict
	if rec := serve(t, h, backupReq(t, http.MethodHead)); rec.Code != http.StatusConflict {
		t.Errorf("HEAD during a download: %d, want 409", rec.Code)
	}
	if rec := serve(t, h, newReq(t, http.MethodHead, "/api/backup", nil)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a guest's HEAD: %d, want 401", rec.Code)
	}
	if f.made != 0 {
		t.Errorf("%d backups made", f.made)
	}
}

// TestBackupErrorBeforeTheFirstByte is a problem like any other's, not a file to save.
func TestBackupErrorBeforeTheFirstByte(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want int
	}{"another download": {errs.ErrConflict, 409}, "the database": {errors.New("disk I/O error"), 500}} {
		t.Run(name, func(t *testing.T) {
			h := api.NewHandler(api.Options{
				Auth: &fakeAuth{}, Backups: &fakeBackups{write: func(context.Context, io.Writer) error { return tc.err }},
			})
			r := backupReq(t, http.MethodGet)
			rec := serve(t, h, r)
			if rec.Code != tc.want || rec.Header().Get("Content-Disposition") != "" {
				t.Errorf("%d %v, want %d and no file", rec.Code, rec.Header(), tc.want)
			}
			validateResponse(t, r, rec)
			decodeProblem(t, rec.Header(), rec.Body.Bytes())
		})
	}
}

// TestBackupErrorAfterTheFirstByte: the client must not take the part it got for a whole file, so the connection breaks off.
func TestBackupErrorAfterTheFirstByte(t *testing.T) {
	var log bytes.Buffer
	srv := httptest.NewServer(api.NewHandler(api.Options{
		Auth: &fakeAuth{}, Logger: testLogger(&log),
		Backups: &fakeBackups{write: func(_ context.Context, w io.Writer) error {
			_, _ = io.WriteString(w, "PK and then")
			return errors.New("disk I/O error")
		}},
	}))
	defer srv.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/backup", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(asAdminReq(req))
	if err == nil {
		var body []byte
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if strings.Contains(string(body), "problem") {
			t.Errorf("a problem was added to the file: %q", body)
		}
	}
	if err == nil {
		t.Error("the client got a complete answer")
	}
	srv.Close() // waits for the handler, which logs
	if !strings.Contains(log.String(), "disk I/O error") {
		t.Errorf("the reason isn't logged: %s", &log)
	}
}
