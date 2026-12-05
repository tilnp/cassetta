package api_test

import (
	"io/fs"
	"net/http"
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
