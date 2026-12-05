package api_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

var bootstrapRE = regexp.MustCompile(`(?s)<script type="application/json" id="cassetta-bootstrap">(.*?)</script>`)

func bootstrapOf(t *testing.T, html string) map[string]any {
	t.Helper()
	m := bootstrapRE.FindAllStringSubmatch(html, -1)
	if len(m) != 1 {
		t.Fatalf("found %d bootstrap scripts, want 1:\n%s", len(m), html)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m[0][1]), &v); err != nil {
		t.Fatalf("bootstrap %q is not JSON: %v", m[0][1], err)
	}
	return v
}

func TestShellCarriesBootstrapJSON(t *testing.T) {
	h := api.NewHandler(api.Options{SPA: spaFS(), Version: "v1.2.3"})
	for _, path := range []string{"/", "/deep/link"} {
		rec := serve(t, h, newReq(t, http.MethodGet, path, nil))
		if got := bootstrapOf(t, rec.Body.String()); got["version"] != "v1.2.3" {
			t.Fatalf("GET %s bootstrap = %v", path, got)
		}
		if !strings.Contains(rec.Body.String(), `src="/assets/index-abc123.js"`) {
			t.Fatalf("the shell lost its script tag: %s", rec.Body)
		}
	}
}

func TestBootstrapValueCannotBreakOut(t *testing.T) {
	evil := `</script><script>alert(1)</script><!--`
	rec := serve(t, api.NewHandler(api.Options{SPA: spaFS(), Version: evil}), newReq(t, http.MethodGet, "/", nil))
	body := rec.Body.String()
	if strings.Contains(body, "<script>alert(1)") || strings.Contains(body, "<!--") {
		t.Fatalf("the value broke out of the JSON script:\n%s", body)
	}
	if got := bootstrapOf(t, body); got["version"] != evil {
		t.Fatalf("bootstrap version = %q, want the value intact after decoding", got["version"])
	}
}

func TestShellWithTemplateLikeTextIsServedVerbatim(t *testing.T) {
	fs := spaFS()
	fs["index.html"].Data = []byte(`<html><head><title>{{.Version}} {{ evil }}</title></head><body></body></html>`)
	rec := serve(t, api.NewHandler(api.Options{SPA: fs, Version: "v9"}), newReq(t, http.MethodGet, "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>{{.Version}} {{ evil }}</title>") {
		t.Fatalf("got %d %s, want the braces kept as text", rec.Code, rec.Body)
	}
}

func TestShellWithoutHeadIsAnError(t *testing.T) {
	fs := spaFS()
	fs["index.html"].Data = []byte(`<html><body>no head</body></html>`)
	rec := serve(t, api.NewHandler(api.Options{SPA: fs}), newReq(t, http.MethodGet, "/", nil))
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

// TestShellIsServedVerbatimAroundTheBootstrap: only the bootstrap element is templated; braces in scripts and
// attributes stay as they are, and </HEAD> in any case is found.
func TestShellIsServedVerbatimAroundTheBootstrap(t *testing.T) {
	head := `<html><head><script>var a = "{{x}}";</script><link rel="icon" href="/i.svg?{{v}}">`
	tail := `</HEAD><body data-x="{{y}}"></body></html>`
	fs := spaFS()
	fs["index.html"].Data = []byte(head + tail)
	rec := serve(t, api.NewHandler(api.Options{SPA: fs, Version: "v1"}), newReq(t, http.MethodGet, "/", nil))
	want := head + `<script type="application/json" id="cassetta-bootstrap">{"version":"v1"}</script>` + tail
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("got %d\n%s\nwant\n%s", rec.Code, rec.Body, want)
	}
}
