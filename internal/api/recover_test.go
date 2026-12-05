package api_test

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

func panicChain(buf *bytes.Buffer, h http.Handler) http.Handler {
	logger := testLogger(buf)
	return api.RequestID(api.AccessLog(logger)(api.Recover(api.NewErrorWriter(logger))(h)))
}

func TestRecoverPanicIsGeneric500(t *testing.T) {
	var buf bytes.Buffer
	h := panicChain(&buf, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("secret detail: SELECT * FROM accounts")
	}))
	rec := serve(t, h, newReq(t, http.MethodGet, "/boom", nil))

	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	p := decodeProblem(t, rec.Header(), rec.Body.Bytes())
	if p.Status != 500 || p.Title != "Something went wrong" {
		t.Fatalf("problem = %+v", p)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "SELECT") {
		t.Fatalf("body leaks the panic: %s", rec.Body)
	}

	var panicLine map[string]any
	for _, l := range logLines(t, &buf) {
		if l["msg"] == "panic" {
			panicLine = l
		}
		if l["msg"] == "request" && l["status"] != float64(500) {
			t.Errorf("access log status = %v, want 500", l["status"])
		}
	}
	if panicLine == nil {
		t.Fatalf("no panic log line: %s", buf.String())
	}
	if !strings.Contains(panicLine["panic"].(string), "SELECT * FROM accounts") {
		t.Errorf("panic log line lacks the value: %v", panicLine)
	}
	if !strings.Contains(panicLine["stack"].(string), "recover_test.go") {
		t.Errorf("panic log line lacks the stack: %v", panicLine)
	}
	if panicLine["requestId"] != p.RequestID {
		t.Errorf("panic log requestId = %v, want %s", panicLine["requestId"], p.RequestID)
	}
}

// A panic after the response started must not end it as if it were complete: the connection is aborted so the
// client sees a broken response, never a truncated 200 it could cache or parse.
func TestRecoverAfterResponseStartedAbortsTheConnection(t *testing.T) {
	var buf bytes.Buffer
	h := panicChain(&buf, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"partial":`)
		_ = http.NewResponseController(w).Flush()
		panic("late")
	}))
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.Start()
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err == nil {
		t.Fatalf("read %q without an error, want an aborted connection", body)
	}
	srv.Close() // waits for the handler, so the log is complete
	if !strings.Contains(buf.String(), `"msg":"panic"`) || !strings.Contains(buf.String(), "late") {
		t.Fatalf("panic not logged: %s", buf.String())
	}
}

func TestRecoverRepanicsErrAbortHandler(t *testing.T) {
	h := api.Recover(api.NewErrorWriter(nil))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if v := recover(); v != http.ErrAbortHandler { //nolint:errorlint // the sentinel is panicked as is
			t.Fatalf("recovered %v, want http.ErrAbortHandler re-panicked", v)
		}
	}()
	serve(t, h, newReq(t, http.MethodGet, "/", nil))
}
