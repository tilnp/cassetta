package caafake_test

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/caafake"
)

const (
	mbidA = "aaaaaaaa-0000-4000-8000-000000000001"
	mbidB = "bbbbbbbb-0000-4000-8000-000000000002"
)

func serve(t *testing.T) (*caafake.Server, string) {
	t.Helper()
	f := caafake.New()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv.URL
}

// answer is a response without its body.
type answer struct {
	StatusCode int
	Header     http.Header
}

// get follows redirects unless follow is false; the error is the one from reading the body.
func get(t *testing.T, url string, follow bool) (answer, []byte, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "test/1")
	c := &http.Client{}
	if !follow {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return answer{resp.StatusCode, resp.Header}, body, err
}

// The archive answers with a 307 to archive.org, which answers with a 302 to a storage host, which sends the picture.
func TestFrontRedirectsTwiceToThePicture(t *testing.T) {
	f, base := serve(t)
	f.AddCover(mbidA)
	first, _, _ := get(t, base+"/release/"+mbidA+"/front-250", false)
	if first.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("the archive: %d, want 307", first.StatusCode)
	}
	second, _, _ := get(t, base+first.Header.Get("Location"), false)
	if second.StatusCode != http.StatusFound {
		t.Fatalf("archive.org: %d, want 302", second.StatusCode)
	}
	for _, size := range []string{"250", "500"} {
		resp, body, err := get(t, base+"/release/"+mbidA+"/front-"+size, true)
		if err != nil || resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" {
			t.Fatalf("front-%s: %d %q, %v", size, resp.StatusCode, resp.Header.Get("Content-Type"), err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(body))
		if err != nil || cfg.Width != map[string]int{"250": 250, "500": 500}[size] || cfg.Height != cfg.Width {
			t.Fatalf("front-%s is %d × %d, %v", size, cfg.Width, cfg.Height, err)
		}
	}
	log := f.Requests()
	if len(log) != 2+3+3 || log[2].MBID != mbidA || log[2].Size != 250 || log[2].UserAgent != "test/1" {
		t.Fatalf("requests = %+v", log)
	}
	if n := f.Fronts(); n != 3 {
		t.Fatalf("Fronts = %d, want the 3 requests for a cover", n)
	}
}

func TestPicturesDifferByMBIDAndStayTheSame(t *testing.T) {
	a, b := caafake.Picture(mbidA, 250), caafake.Picture(mbidB, 250)
	if bytes.Equal(a, b) {
		t.Fatal("two releases have the same picture")
	}
	if !bytes.Equal(a, caafake.Picture(mbidA, 250)) {
		t.Fatal("a release's picture changes")
	}
}

func TestUnknownReleaseIsA404(t *testing.T) {
	f, base := serve(t)
	f.AddCover(mbidA)
	for _, path := range []string{"/release/" + mbidB + "/front-250", "/release/" + mbidA + "/front-333", "/other"} {
		if resp, _, _ := get(t, base+path, true); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, resp.StatusCode)
		}
	}
	f.CoverEverything()
	if resp, _, _ := get(t, base+"/release/"+mbidB+"/front-250", true); resp.StatusCode != http.StatusOK {
		t.Errorf("with a cover for everything: %d", resp.StatusCode)
	}
}

func TestQueuedAnswersComeFirst(t *testing.T) {
	f, base := serve(t)
	f.AddCover(mbidA)
	f.Enqueue(
		caafake.Response{Status: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {"7"}}},
		caafake.Response{Status: http.StatusServiceUnavailable},
		caafake.Response{Status: http.StatusOK, Body: []byte("<html>")},
	)
	url := base + "/release/" + mbidA + "/front-250"
	if resp, _, _ := get(t, url, true); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "7" {
		t.Fatalf("first: %d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if resp, _, _ := get(t, url, true); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second: %d", resp.StatusCode)
	}
	if resp, body, _ := get(t, url, true); resp.StatusCode != http.StatusOK || string(body) != "<html>" {
		t.Fatalf("third: %d %q", resp.StatusCode, body)
	}
	if resp, _, err := get(t, url, true); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("after the queue: %d, %v", resp.StatusCode, err)
	}
}

func TestCutOffBodyFailsWhileItIsRead(t *testing.T) {
	f, base := serve(t)
	f.Enqueue(caafake.Response{Status: http.StatusOK, Body: caafake.Picture(mbidA, 250), CutOff: true})
	_, body, err := get(t, base+"/release/"+mbidA+"/front-250", true)
	if !errors.Is(err, io.ErrUnexpectedEOF) || len(body) == 0 {
		t.Fatalf("%d bytes, %v; want some, then an unexpected end", len(body), err)
	}
}

// A held picture arrives when it is released, and a client that leaves doesn't keep the fake busy.
func TestHoldKeepsPicturesBack(t *testing.T) {
	f, base := serve(t)
	f.AddCover(mbidA)
	release := f.Hold()
	url := base + "/release/" + mbidA + "/front-250"

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if resp, err := http.DefaultClient.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a held picture arrived")
	}
	done := make(chan int, 1)
	go func() {
		resp, err := http.Get(url) //nolint:gosec,noctx // the test server's address
		if err != nil {
			done <- 0
			return
		}
		_ = resp.Body.Close()
		done <- resp.StatusCode
	}()
	release()
	release() // twice does no harm
	if code := <-done; code != http.StatusOK {
		t.Fatalf("after the release: %d", code)
	}
}

// While it is down, every request for a cover is a 503 that says when to try again; queued answers keep their place.
func TestDown(t *testing.T) {
	f, url := serve(t)
	f.AddCover(mbidA)
	f.Enqueue(caafake.Response{Status: http.StatusTeapot})
	f.SetDown(true)
	a, _, err := get(t, url+"/release/"+mbidA+"/front-250", true)
	if err != nil || a.StatusCode != http.StatusServiceUnavailable || a.Header.Get("Retry-After") != "1" {
		t.Fatalf("down: %d %v %v", a.StatusCode, a.Header, err)
	}
	f.SetDown(false)
	for _, want := range []int{http.StatusTeapot, http.StatusOK} {
		if a, _, err := get(t, url+"/release/"+mbidA+"/front-250", true); err != nil || a.StatusCode != want {
			t.Fatalf("up again: %d %v, want %d", a.StatusCode, err, want)
		}
	}
	if n := f.Fronts(); n != 3 {
		t.Errorf("%d requests logged, want 3", n)
	}
}
