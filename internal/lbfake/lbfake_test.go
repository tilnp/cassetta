package lbfake_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbfake"
)

type page struct {
	Payload struct {
		Count   int               `json:"count"`
		UserID  string            `json:"user_id"`
		Listens []json.RawMessage `json:"listens"`
	} `json:"payload"`
}

// answer is a recorded response.
type answer struct {
	StatusCode int
	Header     http.Header
}

func do(t *testing.T, s *lbfake.Server, path string) (answer, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return answer{rec.Code, rec.Header()}, rec.Body.Bytes()
}

// stamps decodes a page and returns its listens' listened_at.
func stamps(t *testing.T, body []byte) []int64 {
	t.Helper()
	var p page
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	if p.Payload.Count != len(p.Payload.Listens) {
		t.Fatalf("count %d, %d listens", p.Payload.Count, len(p.Payload.Listens))
	}
	out := make([]int64, len(p.Payload.Listens))
	for i, l := range p.Payload.Listens {
		r, err := listen.DecodeLB(l)
		if err != nil {
			t.Fatalf("listen %d: %v", i, err)
		}
		ts, _ := listen.ListenedAt(r.ListenedAt)
		out[i] = ts
	}
	return out
}

func seeded(t *testing.T, stamps ...int64) *lbfake.Server {
	t.Helper()
	s := lbfake.New()
	for i, ts := range stamps {
		s.Add("rob", lbfake.Listen(ts, "msid-"+strconv.Itoa(i), "Artist", "Track"))
	}
	return s
}

// LB's paging (ADR-0017): newest first, max_ts and min_ts exclusive, count 25 by default and at most 1,000.
func TestListensPageNewestFirstWithExclusiveBounds(t *testing.T) {
	s := seeded(t, 100, 300, 200, 200, 400)
	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"", []int64{400, 300, 200, 200, 100}},
		{"?max_ts=300", []int64{200, 200, 100}},
		{"?max_ts=301&count=2", []int64{300, 200}},
		{"?min_ts=200", []int64{400, 300}},
		{"?max_ts=100", []int64{}},
	} {
		resp, body := do(t, s, "/1/user/rob/listens"+tc.query)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %d %s", tc.query, resp.StatusCode, body)
		}
		if got := stamps(t, body); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestListensCountDefaultsTo25AndCapsAt1000(t *testing.T) {
	s := lbfake.New()
	for i := range 1200 {
		s.Add("rob", lbfake.Listen(int64(1000+i), "m"+strconv.Itoa(i), "A", "T"))
	}
	for query, want := range map[string]int{"": 25, "?count=5000": 1000, "?count=1000": 1000} {
		_, body := do(t, s, "/1/user/rob/listens"+query)
		if got := len(stamps(t, body)); got != want {
			t.Errorf("%q: %d listens, want %d", query, got, want)
		}
	}
}

// LB refuses both bounds in one call, and a bound or count that isn't a number.
func TestListensRefusesBothBoundsAndBadParameters(t *testing.T) {
	s := seeded(t, 100)
	for _, q := range []string{"?max_ts=5&min_ts=1", "?max_ts=x", "?count=0", "?count=-1", "?min_ts=1.5"} {
		if resp, _ := do(t, s, "/1/user/rob/listens"+q); resp.StatusCode != 400 {
			t.Errorf("%s: %d, want 400", q, resp.StatusCode)
		}
	}
}

func TestUnknownUserIs404(t *testing.T) {
	s := seeded(t, 100)
	for _, p := range []string{"/1/user/nobody/listens", "/1/user/nobody/listen-count", "/1/elsewhere"} {
		if resp, _ := do(t, s, p); resp.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", p, resp.StatusCode)
		}
	}
}

// listen-count is the number of listens, unless a test sets another (to make the reconciliation fail).
func TestListenCount(t *testing.T) {
	s := seeded(t, 100, 200, 300)
	count := func() int64 {
		resp, body := do(t, s, "/1/user/rob/listen-count")
		var c struct {
			Payload struct {
				Count int64 `json:"count"`
			} `json:"payload"`
		}
		if resp.StatusCode != 200 || json.Unmarshal(body, &c) != nil {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		return c.Payload.Count
	}
	if n := count(); n != 3 {
		t.Fatalf("count %d, want 3", n)
	}
	s.SetCount("rob", 10)
	if n := count(); n != 10 {
		t.Fatalf("count %d after SetCount, want 10", n)
	}
}

// Responses queued with Enqueue answer the next requests (a 429 with its rate-limit headers, a 500), then the fake
// answers normally again; every request is logged.
func TestEnqueuedResponsesAnswerFirst(t *testing.T) {
	s := seeded(t, 100)
	s.Enqueue(lbfake.Response{Status: 429, Header: http.Header{"X-Ratelimit-Reset-In": {"7"}}},
		lbfake.Response{Status: 500, Body: "oops"}, lbfake.HTMLPage("a script"))
	if n := s.Queued(); n != 3 {
		t.Fatalf("%d queued, want 3", n)
	}
	resp, _ := do(t, s, "/1/user/rob/listens?count=1")
	if resp.StatusCode != 429 || resp.Header.Get("X-RateLimit-Reset-In") != "7" {
		t.Fatalf("first: %d %v", resp.StatusCode, resp.Header)
	}
	if resp, _ := do(t, s, "/1/user/rob/listens"); resp.StatusCode != 500 {
		t.Fatalf("second: %d", resp.StatusCode)
	}
	resp, body := do(t, s, "/1/user/rob/listens")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" || !strings.Contains(string(body), "a script") {
		t.Fatalf("an HTML page: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	if n := s.Queued(); n != 0 {
		t.Fatalf("%d queued, want none left", n)
	}
	resp, body = do(t, s, "/1/user/rob/listens?max_ts=200")
	if resp.StatusCode != 200 || len(stamps(t, body)) != 1 {
		t.Fatalf("after them: %d %s", resp.StatusCode, body)
	}
	for _, h := range []string{"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset-In"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("no %s on a normal answer", h)
		}
	}
	reqs := s.Requests()
	if len(reqs) != 4 || reqs[3].Path != "/1/user/rob/listens" || reqs[3].Query.Get("max_ts") != "200" {
		t.Fatalf("requests: %+v", reqs)
	}
}

// SetRemaining makes the fake report an exhausted window, as LB does before it answers 429.
func TestSetRemaining(t *testing.T) {
	s := seeded(t, 100)
	s.SetRemaining(0, 3)
	resp, _ := do(t, s, "/1/user/rob/listens")
	if resp.Header.Get("X-RateLimit-Remaining") != "0" || resp.Header.Get("X-RateLimit-Reset-In") != "3" {
		t.Fatalf("headers %v", resp.Header)
	}
}

// ListenJSON writes a Raw the way LB does, mapping included, so DecodeLB reads it back unchanged.
func TestListenJSONRoundTrips(t *testing.T) {
	r := listen.Raw{
		ListenedAt: "1700000000", RecordingMSID: "msid-1", InsertedAt: 1700000100, ArtistName: "A feat. B",
		TrackName: "Song", ReleaseName: "Album", ReleaseArtistName: "A", ArtistNames: []string{"A", "B"},
		ReleaseGroupMBID: "rg", DurationMS: 215000,
		Mapping: listen.Mapping{
			RecordingMBID: "rec", ReleaseMBID: "rel", CAAReleaseMBID: "caa", ArtistMBIDs: []string{"a1", "b1"},
			MBArtists: []credits.MBArtist{{CreditName: "A", MBID: "a1", JoinPhrase: " feat. "}, {CreditName: "B", MBID: "b1"}},
		},
	}
	got, err := listen.DecodeLB(lbfake.ListenJSON(r))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, r) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, r)
	}
}
