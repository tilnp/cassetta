package api_test

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tilnp/cassetta/internal/api"
)

const shellHTML = `<!doctype html><html lang="en"><head><title>Cassetta</title>` +
	`<script type="module" crossorigin src="/assets/index-abc123.js"></script></head>` +
	`<body><div id="root"></div></body></html>`

func spaFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":              {Data: []byte(shellHTML)},
		"assets/index-abc123.js":  {Data: []byte("console.log(1)")},
		"assets/index-def456.css": {Data: []byte("body{}")},
		"favicon.svg":             {Data: []byte("<svg/>")},
	}
}

func spaHandler(t *testing.T) http.Handler {
	t.Helper()
	return api.NewHandler(api.Options{SPA: spaFS()})
}

func init() {
	allRoutes = append(allRoutes,
		routeCase{"SPA shell", http.MethodGet, "/"},
		routeCase{"SPA deep link", http.MethodGet, "/stats/artists"},
		routeCase{"SPA asset", http.MethodGet, "/assets/index-abc123.js"},
		routeCase{"SPA missing asset", http.MethodGet, "/assets/nope.js"},
	)
}

func TestSPAServesTheShellForDeepLinks(t *testing.T) {
	h := spaHandler(t)
	for _, path := range []string{"/", "/stats/artists", "/rewind/2026", "/index.html", "/assets"} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Errorf("GET %s = %d %q, want the shell", path, rec.Code, rec.Body)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s Content-Type = %q", path, ct)
		}
	}
}

func TestSPAServesFiles(t *testing.T) {
	h := spaHandler(t)
	for path, ct := range map[string]string{
		"/assets/index-abc123.js":  "text/javascript",
		"/assets/index-def456.css": "text/css",
		"/favicon.svg":             "image/svg+xml",
	} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), ct) {
			t.Errorf("GET %s = %d %s, want 200 %s", path, rec.Code, rec.Header().Get("Content-Type"), ct)
		}
	}
}

func TestSPAMissingAssetIs404NotTheShell(t *testing.T) {
	rec := serve(t, spaHandler(t), newReq(t, http.MethodGet, "/assets/index-old999.js", nil))
	if rec.Code != 404 {
		t.Fatalf("missing asset = %d, want 404", rec.Code)
	}
	decodeProblem(t, rec.Header(), rec.Body.Bytes())
}

func TestSPAHead(t *testing.T) {
	rec := serve(t, spaHandler(t), newReq(t, http.MethodHead, "/stats", nil))
	if rec.Code != 200 {
		t.Fatalf("HEAD = %d, want 200", rec.Code)
	}
}

func TestSPAPathTraversalStaysInside(t *testing.T) {
	h := spaHandler(t)
	for _, path := range []string{"/../../etc/passwd", "/assets/../../go.mod", "/%2e%2e/%2e%2e/etc/passwd"} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if strings.Contains(rec.Body.String(), "root:") {
			t.Fatalf("GET %s escaped the bundle", path)
		}
	}
}

func TestWithoutSPAUnknownPathsAre404(t *testing.T) {
	rec := serve(t, api.NewHandler(api.Options{}), newReq(t, http.MethodGet, "/stats", nil))
	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// web.Dist() is an fs.Sub, which answers fs.ErrInvalid (not ErrNotExist) for names that fail fs.ValidPath.
func TestSPAInvalidPathNameIsNotA500(t *testing.T) {
	sub, err := fs.Sub(fstest.MapFS{"dist/index.html": spaFS()["index.html"]}, "dist")
	if err != nil {
		t.Fatal(err)
	}
	h := api.NewHandler(api.Options{SPA: sub})
	for _, path := range []string{"/%FF", "/a/%FF%FE", "/assets/%FF"} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if rec.Code >= 500 {
			t.Errorf("GET %s = %d, want no 5xx", path, rec.Code)
		}
	}
}

// assertNoLibraryError fails when a response is an error not written by the ErrorWriter (ADR-0025).
func assertNoLibraryError(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("%s: library error %d %q", what, rec.Code, rec.Body)
	}
	if rec.Code >= 400 {
		p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
		if p.RequestID == "" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: problem %+v with Cache-Control %q", what, p, rec.Header().Get("Cache-Control"))
		}
	}
}

// Ranges and preconditions on bundle files are ignored: the files are small, and http.ServeContent answers them
// with its own plain-text 416 or 412.
func TestSPAIgnoresRangesAndPreconditions(t *testing.T) {
	h := spaHandler(t)
	for _, hdr := range [][2]string{
		{"Range", "bytes=999999999-"},
		{"Range", "bytes=0-3"},
		{"If-Range", "\"x\""},
		{"If-Match", `"nope"`},
		{"If-Unmodified-Since", "Mon, 01 Jan 1990 00:00:00 GMT"},
	} {
		r := newReq(t, http.MethodGet, "/assets/index-abc123.js", nil)
		r.Header.Set(hdr[0], hdr[1])
		rec := serve(t, h, r)
		assertNoLibraryError(t, hdr[0]+": "+hdr[1], rec)
		if rec.Code != 200 || rec.Body.String() != "console.log(1)" || rec.Header().Get("Content-Range") != "" {
			t.Errorf("%s: got %d %q %v, want the whole file", hdr[0], rec.Code, rec.Body, rec.Header())
		}
	}
}

// An encoded "..": the name is cleaned and confined by the handler, not refused by the library as a plain-text 400.
func TestSPAEncodedDotDotIsNoLibraryError(t *testing.T) {
	h := spaHandler(t)
	for _, p := range []string{"/assets/..%2Ffavicon.svg", "/x/..%2Ffavicon.svg", "/assets/..%2F..%2F..%2Fetc%2Fpasswd"} {
		rec := serve(t, h, newReq(t, http.MethodGet, p, nil))
		assertNoLibraryError(t, p, rec)
		if strings.Contains(rec.Body.String(), "root:") {
			t.Errorf("%s escaped the bundle", p)
		}
	}
}

// failingSeekFS serves files whose Seek fails with a message that must never reach the client.
type failingSeekFS struct{ fstest.MapFS }

type failingSeekFile struct{ fs.File }

func (failingSeekFile) Read([]byte) (int, error) { return 0, errors.New("secret read detail") }
func (failingSeekFile) Seek(int64, int) (int64, error) {
	return 0, errors.New("secret seek detail")
}

func (f failingSeekFS) Open(name string) (fs.File, error) {
	file, err := f.MapFS.Open(name)
	if err != nil || name == "index.html" {
		return file, err
	}
	return failingSeekFile{file}, nil
}

func TestSPAFileServingErrorIsAProblem(t *testing.T) {
	var buf bytes.Buffer
	h := api.NewHandler(api.Options{SPA: failingSeekFS{spaFS()}, Logger: testLogger(&buf)})
	rec := serve(t, h, newReq(t, http.MethodGet, "/assets/index-abc123.js", nil))
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	assertNoLibraryError(t, "failing seek", rec)
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("body leaks the error: %s", rec.Body)
	}
	if !strings.Contains(buf.String(), `"level":"ERROR","msg":"request failed"`) {
		t.Fatalf("the 500 was not logged at error level: %s", buf.String())
	}
}

// brokenFS fails Stat or Open with a *fs.PathError that names the client's path.
type brokenFS struct {
	fstest.MapFS
	statFails, openFails bool
	plain                bool // a plain error with the name in its text instead of a *fs.PathError
}

var errDisk = errors.New("disk on fire")

func (b brokenFS) Stat(name string) (fs.FileInfo, error) {
	if b.statFails && name != "index.html" {
		if b.plain {
			return nil, errors.New("stat " + name + ": " + errDisk.Error())
		}
		return nil, &fs.PathError{Op: "stat", Path: name, Err: errDisk}
	}
	return fs.Stat(fstest.MapFS{"index.html": b.MapFS["index.html"], name: {Data: []byte("x")}}, name)
}

func (b brokenFS) Open(name string) (fs.File, error) {
	if b.openFails && name != "index.html" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errDisk}
	}
	return b.MapFS.Open(name)
}

// A file system error is a 500 whose log line keeps the cause but never the path the client sent.
func TestSPAFileSystemErrorNeverLogsThePath(t *testing.T) {
	for _, b := range []brokenFS{{spaFS(), true, false, false}, {spaFS(), false, true, false}, {spaFS(), true, false, true}} {
		var buf bytes.Buffer
		h := api.NewHandler(api.Options{SPA: b, Logger: testLogger(&buf)})
		rec := serve(t, h, newReq(t, http.MethodGet, "/xsecretpath.txt", nil))
		if rec.Code != 500 {
			t.Fatalf("stat %v open %v: status = %d, want 500", b.statFails, b.openFails, rec.Code)
		}
		if strings.Contains(buf.String(), "xsecretpath") {
			t.Errorf("stat %v open %v: the log has the path: %s", b.statFails, b.openFails, buf.String())
		}
		if !b.plain && !strings.Contains(buf.String(), "disk on fire") {
			t.Errorf("stat %v open %v: the log lost the cause: %s", b.statFails, b.openFails, buf.String())
		}
	}
}
