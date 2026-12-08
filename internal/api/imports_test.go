package api_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/domain/errs"
	domainlisten "github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/services/importexport"
)

// fakeImports serves fixed imports.
type fakeImports struct {
	jobs map[int64]importexport.Job
}

func (f *fakeImports) Start(context.Context, io.Reader, bool) (importexport.Job, error) {
	return importexport.Job{}, errs.ErrUnavailable
}

func (f *fakeImports) Job(_ context.Context, id int64) (importexport.Job, error) {
	j, ok := f.jobs[id]
	if !ok {
		return importexport.Job{}, fmt.Errorf("test: %w", errs.ErrNotFound)
	}
	return j, nil
}

func getImport(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := serve(t, h, asAdminReq(newReq(t, http.MethodGet, path, nil)))
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func TestGetImport(t *testing.T) {
	created, finished := time.Unix(1_700_000_000, 0).UTC(), time.Unix(1_700_000_090, 0).UTC()
	f := &fakeImports{jobs: map[int64]importexport.Job{
		1: {ID: 1, Status: importexport.StatusRunning, Bytes: 2048, CreatedAt: created},
		2: {
			ID: 2, Status: importexport.StatusOK, Bytes: 4096, Total: 10, Counted: true, CreatedAt: created, FinishedAt: finished,
			Progress: importexport.Progress{Listens: 10, Inserted: 6, Rejected: map[domainlisten.Reason]int64{
				domainlisten.ReasonMalformed: 1, domainlisten.ReasonFractional: 1,
			}},
		},
		3: {
			ID: 3, Status: importexport.StatusFailed, Error: importexport.ClassTooManyMalformed, Bytes: 1, Total: 0,
			CreatedAt: created, FinishedAt: finished,
		},
		4: {ID: 4, Status: importexport.StatusFailed, Error: "from_a_later_version", CreatedAt: created, FinishedAt: finished},
	}}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Imports: f})
	zero := `"malformed":0,"missingMsid":0,"fractionalListenedAt":0,"invalidListenedAt":0,"blankArtistName":0,"blankTrackName":0`
	for path, want := range map[string]string{
		"/api/imports/1": `{"id":1,"status":"running","bytes":2048,"total":null,"listens":0,"inserted":0,"duplicates":0,` +
			`"rejected":{` + zero + `},"error":null,"createdAt":"2023-11-14T22:13:20Z","finishedAt":null}`,
		"/api/imports/2": `{"id":2,"status":"ok","bytes":4096,"total":10,"listens":10,"inserted":6,"duplicates":2,` +
			`"rejected":{"malformed":1,"missingMsid":0,"fractionalListenedAt":1,"invalidListenedAt":0,"blankArtistName":0,` +
			`"blankTrackName":0},"error":null,"createdAt":"2023-11-14T22:13:20Z","finishedAt":"2023-11-14T22:14:50Z"}`,
		"/api/imports/3": `{"id":3,"status":"failed","bytes":1,"total":null,"listens":0,"inserted":0,"duplicates":0,` +
			`"rejected":{` + zero + `},"error":"tooManyMalformed","createdAt":"2023-11-14T22:13:20Z",` +
			`"finishedAt":"2023-11-14T22:14:50Z"}`,
		"/api/imports/4": `{"id":4,"status":"failed","bytes":0,"total":null,"listens":0,"inserted":0,"duplicates":0,` +
			`"rejected":{` + zero + `},"error":"internal","createdAt":"2023-11-14T22:13:20Z",` +
			`"finishedAt":"2023-11-14T22:14:50Z"}`,
	} {
		if code, body := getImport(t, h, path); code != 200 || !sameJSON(t, body, want) {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	for path, code := range map[string]int{"/api/imports/5": 404, "/api/imports/0": 400, "/api/imports/x": 400} {
		if got, body := getImport(t, h, path); got != code {
			t.Errorf("%s: %d %s, want %d", path, got, body, code)
		}
	}
	if rec := serve(t, h, newReq(t, http.MethodGet, "/api/imports/1", nil)); rec.Code != 401 {
		t.Fatalf("a guest: %d, want 401", rec.Code)
	}
}

func TestImportsWithoutAServiceAre503(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}})
	if code, _ := getImport(t, h, "/api/imports/1"); code != 503 {
		t.Fatalf("got %d, want 503", code)
	}
}
