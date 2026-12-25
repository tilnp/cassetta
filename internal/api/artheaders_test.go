package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/caafake"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/art"
)

type panickingArt struct{}

func (panickingArt) Cover(context.Context, art.Kind, int64, art.Size, art.Signed) ([]byte, error) {
	panic("a bug")
}

func (panickingArt) Addresses(context.Context) (art.Addresses, error) { panic("a bug") }

const artCSP = "default-src 'none'; sandbox"

// assertArtHeaders checks what every answer under /api/art/ carries (ADR-0020 amendment 2026-12-25): a browser that opens it
// can take it for nothing but a picture. Exactly one value each: a second CSP or type would be the app's.
func assertArtHeaders(t *testing.T, h http.Header) {
	t.Helper()
	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "Content-Security-Policy": artCSP, "Content-Disposition": "inline",
		"Referrer-Policy": "same-origin", "Cross-Origin-Opener-Policy": "same-origin", // as everywhere
	} {
		if got := h.Values(k); len(got) != 1 || got[0] != want {
			t.Errorf("%s = %q, want one %q", k, got, want)
		}
	}
}

// send sends a request over a real connection, so the headers are what net/http sends.
func send(t *testing.T, srv *httptest.Server, method, path, ifNoneMatch string) (status int, header http.Header, body []byte) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ifNoneMatch != "" {
		r.Header.Set("If-None-Match", ifNoneMatch)
	}
	resp, err := srv.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err = io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, body
}

func TestArtHeaders(t *testing.T) {
	cover := &fakeArt{cover: caafake.Picture("a", 250)}
	const problem = "application/problem+json"
	for name, tc := range map[string]struct {
		art                 api.Art
		method, path, match string
		status              int
		contentType         string
	}{
		"a cover":        {art: cover, status: 200, contentType: "image/jpeg"},
		"HEAD":           {art: cover, method: http.MethodHead, status: 200, contentType: "image/jpeg"},
		"not modified":   {art: cover, match: "*", status: 304, contentType: ""}, // net/http sends none
		"no cover":       {art: &fakeArt{err: errs.ErrNotFound}, status: 404, contentType: problem},
		"a bad kind":     {art: cover, path: "/api/art/album/7?size=small&cover=x&sig=x", status: 400, contentType: problem},
		"no such path":   {art: cover, path: "/api/art/release", status: 404, contentType: problem},
		"another method": {art: cover, method: http.MethodDelete, status: 405, contentType: problem},
		"a failure":      {art: &fakeArt{err: io.ErrUnexpectedEOF}, status: 500, contentType: problem},
		"a panic":        {art: panickingArt{}, status: 500, contentType: problem},
		"stopping":       {art: &fakeArt{err: errs.ErrUnavailable}, status: 503, contentType: problem},
		"no service":     {status: 503, contentType: problem},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(api.NewHandler(api.Options{Art: tc.art, SPA: spaFS()}))
			defer srv.Close()
			if tc.method == "" {
				tc.method = http.MethodGet
			}
			if tc.path == "" {
				tc.path = coverPath
			}
			status, header, body := send(t, srv, tc.method, tc.path, tc.match)
			if status != tc.status {
				t.Fatalf("status %d, want %d: %s", status, tc.status, body)
			}
			assertArtHeaders(t, header)
			if got := header.Get("Content-Type"); got != tc.contentType {
				t.Errorf("Content-Type %q, want %q", got, tc.contentType)
			}
		})
	}
}

// Every other route keeps the app's policy, one that only looks like the covers' too.
func TestOtherRoutesKeepTheAppsPolicy(t *testing.T) {
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, SPA: spaFS()})
	paths := []routeCase{
		{"art without an entity", http.MethodGet, "/api/art"},
		{"a longer name", http.MethodGet, "/api/artists/1"},
		{"a page", http.MethodGet, "/art/release/1"},
		{"the app", http.MethodGet, "/"},
	}
	for _, o := range operationsOf(t, spec) {
		if !strings.HasPrefix(o.path, "/api/art/") {
			paths = append(paths, routeCase{o.path, o.method, o.path})
		}
	}
	for _, rc := range paths {
		rec := serve(t, h, newReq(t, rc.method, rc.path, nil))
		assertSecurityHeaders(t, rec.Header(), false)
		if got := rec.Header().Get("Content-Disposition"); got != "" {
			t.Errorf("%s: Content-Disposition %q", rc.name, got)
		}
	}
}
