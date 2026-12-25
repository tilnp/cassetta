package api_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
	"github.com/tilnp/cassetta/internal/caafake"
	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/art"
)

// fakeArt answers a cover or an error and records what it was asked for.
type fakeArt struct {
	cover []byte
	err   error
	asked []string
}

func (f *fakeArt) Cover(ctx context.Context, kind art.Kind, id int64, size art.Size, a art.Signed) ([]byte, error) {
	f.asked = append(f.asked, fmt.Sprintf("%s %d %d %s %s admin=%v", kind, id, size, a.Cover, a.Sig, access.RoleOf(ctx) == access.Admin))
	return f.cover, f.err
}

func (f *fakeArt) Addresses(context.Context) (art.Addresses, error) { return art.Addresses{}, f.err }

const coverPath = "/api/art/release/7?size=small&cover=secretcover&sig=secretsignature"

func getCover(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := serve(t, h, r)
	validateResponse(t, r, rec)
	return rec
}

// ADR-0022: the cover as the service gives it, for a guest and the admin, kept by the browser for a day.
func TestGetCover(t *testing.T) {
	f := &fakeArt{cover: caafake.Picture("a", 250)}
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Art: f})
	for path, want := range map[string]string{
		coverPath: "release 7 250 secretcover secretsignature",
		"/api/art/track/9223372036854775807?size=large&cover=c-_&sig=x-_": "track 9223372036854775807 500 c-_ x-_",
		"/api/art/artist/1?sig=&cover=&size=small":                        "artist 1 250  ",
	} {
		for _, admin := range []bool{false, true} {
			r := newReq(t, http.MethodGet, path, nil)
			if admin {
				r = asAdminReq(r)
			}
			rec := getCover(t, h, r)
			if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), f.cover) {
				t.Fatalf("%s: %d, %d bytes", path, rec.Code, rec.Body.Len())
			}
			for k, v := range map[string]string{
				"Content-Type": "image/jpeg", "Cache-Control": "private, max-age=86400", "Content-Length": fmt.Sprint(len(f.cover)),
			} {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s: %s = %q, want %q", path, k, got, v)
				}
			}
			if got, want := f.asked[len(f.asked)-1], fmt.Sprintf("%s admin=%v", want, admin); got != want {
				t.Errorf("%s: the service was asked for %q, want %q", path, got, want)
			}
		}
	}
}

// RFC 9110 section 5.3: a list sent as several header lines is the same as one line, and an empty one is none.
func TestGetCoverWithSeveralIfNoneMatchLines(t *testing.T) {
	h := api.NewHandler(api.Options{Auth: &fakeAuth{}, Art: &fakeArt{cover: caafake.Picture("a", 250)}})
	etag := getCover(t, h, newReq(t, http.MethodGet, coverPath, nil)).Header().Get("ETag")
	for _, tc := range []struct {
		lines []string
		want  int
	}{
		{[]string{`"x"`, etag}, 304},
		{[]string{etag, `"x", "y"`}, 304},
		{[]string{`"x"`, `"y"`}, 200},
		{[]string{""}, 200},
		{[]string{"", etag}, 304},
	} {
		r := newReq(t, http.MethodGet, coverPath, nil)
		r.Header["If-None-Match"] = tc.lines
		if rec := getCover(t, h, r); rec.Code != tc.want {
			t.Errorf("If-None-Match %q: %d, want %d", tc.lines, rec.Code, tc.want)
		}
	}
}

// A client that has the cover gets a 304 without it; another cover has another ETag.
func TestCoverETag(t *testing.T) {
	f := &fakeArt{cover: caafake.Picture("a", 250)}
	h := api.NewHandler(api.Options{Art: f})
	etag := getCover(t, h, newReq(t, http.MethodGet, coverPath, nil)).Header().Get("ETag")
	if len(etag) < 20 || etag[0] != '"' || etag[len(etag)-1] != '"' {
		t.Fatalf("ETag %q, want a strong one", etag)
	}
	for match, want := range map[string]int{
		etag: 304, "W/" + etag: 304, `"other", ` + etag: 304, `"other",W/` + etag + ` , "x"`: 304, "*": 304,
		`"other"`: 200, strings.Trim(etag, `"`): 200, "": 200, etag[:10] + `"`: 200,
	} {
		rec := getCover(t, h, with(newReq(t, http.MethodGet, coverPath, nil), "If-None-Match", match))
		if rec.Code != want || rec.Header().Get("ETag") != etag || rec.Header().Get("Cache-Control") != "private, max-age=86400" {
			t.Errorf("If-None-Match %s: %d, ETag %q, Cache-Control %q; want %d", match, rec.Code, rec.Header().Get("ETag"),
				rec.Header().Get("Cache-Control"), want)
		}
		if want == 304 && rec.Body.Len() != 0 {
			t.Errorf("If-None-Match %s: a 304 with %d bytes", match, rec.Body.Len())
		}
	}
	f.cover = caafake.Picture("b", 250)
	if rec := getCover(t, h, with(newReq(t, http.MethodGet, coverPath, nil), "If-None-Match", etag)); rec.Code != 200 || rec.Header().Get("ETag") == etag {
		t.Errorf("another cover: %d with ETag %q, the old one is %q", rec.Code, rec.Header().Get("ETag"), etag)
	}
}

// No cover is a 404 for whatever reason, also for a client that has one; it isn't kept, and nothing of the address is in
// the answer or the log.
func TestCoverProblems(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want int
	}{
		"no cover":    {fmt.Errorf("art: no cover: %w", errs.ErrNotFound), 404},
		"stopping":    {errs.ErrUnavailable, 503},
		"a failure":   {errors.New("art: read the setting: database is locked at /data/cassetta.db"), 500},
		"not wired":   {nil, 503},
		"client gone": {context.Canceled, 500}, // the request is still live: the server's own cancellation
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			o := api.Options{Logger: testLogger(&log), Art: &fakeArt{err: tc.err}}
			if name == "not wired" {
				o.Art = nil
			}
			rec := getCover(t, api.NewHandler(o), with(newReq(t, http.MethodGet, coverPath, nil), "If-None-Match", "*"))
			if rec.Code != tc.want || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("ETag") != "" {
				t.Errorf("%d, Cache-Control %q, ETag %q; want %d, no-store and none", rec.Code, rec.Header().Get("Cache-Control"),
					rec.Header().Get("ETag"), tc.want)
			}
			decodeProblem(t, rec.Header(), rec.Body.Bytes())
			if all := rec.Body.String() + log.String(); strings.Contains(all, "secretsignature") || strings.Contains(all, "secretcover") || strings.Contains(rec.Body.String(), "/data") {
				t.Errorf("the address or a path leaked: %s", all)
			}
			if !strings.Contains(log.String(), `"route":"GET /api/art/{kind}/{id}"`) {
				t.Errorf("log %s", log.String())
			}
		})
	}
}

// What is no address of a cover is a 400 that names the parameter, never the value.
func TestCoverValidation(t *testing.T) {
	f := &fakeArt{}
	h := api.NewHandler(api.Options{Art: f})
	for path, want := range map[string][]string{
		"/api/art/album/7?size=small&cover=c&sig=x":                              {"kind:enum"},
		"/api/art/release/0?size=small&cover=c&sig=x":                            {"id:minimum"},
		"/api/art/release/abc?size=small&cover=c&sig=x":                          {"id:type"},
		"/api/art/release/7?size=huge&cover=c&sig=x":                             {"size:enum"},
		"/api/art/release/7?cover=c&sig=x":                                       {"size:required"},
		"/api/art/release/7?size=small&cover=c":                                  {"sig:required"},
		"/api/art/release/7?size=small&cover=c&sig=" + strings.Repeat("a", 65):   {"sig:maxLength"},
		"/api/art/release/7?size=small&sig=x":                                    {"cover:required"},
		"/api/art/release/7?size=small&sig=x&cover=" + strings.Repeat("a", 65):   {"cover:maxLength"},
		"/api/art/release/99999999999999999999?size=small&cover=c&sig=xsecretid": nil, // over int64: some 400
	} {
		rec := getCover(t, h, newReq(t, http.MethodGet, path, nil))
		if got := problemFields(t, rec); rec.Code != 400 || want != nil && !slices.Equal(got, want) {
			t.Errorf("%s: %d %q, want 400 %q", path, rec.Code, got, want)
		}
	}
	if len(f.asked) != 0 {
		t.Errorf("the service was asked: %q", f.asked)
	}
}
