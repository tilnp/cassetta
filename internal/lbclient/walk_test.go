package lbclient_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbclient"
	"github.com/tilnp/cassetta/internal/lbfake"
)

// walk collects what Walk yields: msids (or "malformed") in order.
func walk(t *testing.T, c *lbclient.Client, w lbclient.Window) []string {
	t.Helper()
	var got []string
	err := c.Walk(t.Context(), "rob", w, func(page []lbclient.Listen) error {
		for _, l := range page {
			if l.Malformed {
				got = append(got, "malformed")
				continue
			}
			got = append(got, l.Raw.RecordingMSID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// fakeWith seeds rob's listens: one per stamp, msid "m<i>".
func fakeWith(stamps ...int64) *lbfake.Server {
	fake := lbfake.New()
	fake.AddUser("rob")
	for i, ts := range stamps {
		fake.Add("rob", lbfake.Listen(ts, fmt.Sprintf("m%d", i), "A", "T"))
	}
	return fake
}

func noMinTS(t *testing.T, fake *lbfake.Server) {
	t.Helper()
	for _, r := range fake.Requests() {
		if r.Query.Has("min_ts") {
			t.Fatalf("a request with min_ts: %v", r.Query)
		}
	}
}

func sorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

// ADR-0017: listens in the same second as a page's last one are fetched again with the next page and deduplicated,
// so none is lost or yielded twice.
func TestWalkKeepsSameSecondListensAcrossPageBoundaries(t *testing.T) {
	stamps := []int64{100, 100, 100, 99, 99, 98, 97, 97, 96, 96, 96, 95}
	fake := fakeWith(stamps...)
	got := walk(t, serve(t, fake, newClock(), 4), lbclient.Window{})
	want := make([]string, len(stamps))
	for i := range stamps {
		want[i] = fmt.Sprintf("m%d", i)
	}
	if !slices.Equal(sorted(got), sorted(want)) {
		t.Fatalf("yielded %v, want each of %v once", got, want)
	}
	noMinTS(t, fake)
}

// The same property over random stamps with many collisions, whenever no second holds a full page.
func TestWalkYieldsEveryListenOnceProperty(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8)) //nolint:gosec // seeded on purpose: a reproducible property test
	for run := range 200 {
		pageSize := 2 + r.IntN(5)
		n := r.IntN(12*(pageSize-1) + 1) // 12 seconds, each fewer than a page
		stamps := make([]int64, n)
		perSecond := map[int64]int{}
		for i := range stamps {
			for {
				ts := int64(1000 + r.IntN(12))
				if perSecond[ts] < pageSize-1 {
					stamps[i], perSecond[ts] = ts, perSecond[ts]+1
					break
				}
			}
		}
		fake := fakeWith(stamps...)
		got := walk(t, serve(t, fake, newClock(), pageSize), lbclient.Window{})
		want := make([]string, n)
		for i := range stamps {
			want[i] = fmt.Sprintf("m%d", i)
		}
		if !slices.Equal(sorted(got), sorted(want)) {
			t.Fatalf("run %d (page %d, stamps %v): yielded %v", run, pageSize, stamps, got)
		}
		noMinTS(t, fake)
	}
}

// Since: the walk stops once a page reaches below it, and yields nothing it knows to be older. Before: nothing at
// or after it.
func TestWalkStaysInsideItsWindow(t *testing.T) {
	fake := fakeWith(10, 20, 30, 40, 50, 60, 70, 80, 90)
	got := walk(t, serve(t, fake, newClock(), 2), lbclient.Window{Before: 80, Since: 40})
	if !slices.Equal(sorted(got), []string{"m3", "m4", "m5", "m6"}) {
		t.Fatalf("yielded %v, want m3..m6 (40 to 70)", got)
	}
	if q := fake.Requests()[0].Query; q.Get("max_ts") != "80" {
		t.Fatalf("first request %v", q)
	}
	if n := len(fake.Requests()); n != 4 { // 70 60 | 60 50 | 50 40 | 40 30: below 40, stop
		t.Fatalf("%d requests, want 4", n)
	}
}

// A page that is all one second moves the walk below that second: nothing is lost when the page isn't full.
func TestWalkMovesPastASecondThatFillsNoPage(t *testing.T) {
	fake := fakeWith(60, 50, 50, 40) // 60 50 50 | 50 50 40 | 40: all one second, not full | (empty)
	got := walk(t, serve(t, fake, newClock(), 3), lbclient.Window{})
	if !slices.Equal(sorted(got), []string{"m0", "m1", "m2", "m3"}) {
		t.Fatalf("yielded %v", got)
	}
}

// More listens in one second than a page holds can't be paged through by max_ts: the rest of that second is
// skipped, reported to Window.Skipped, and the log says so (without the time or any listen data).
func TestWalkSkipsTheRestOfASecondThatFillsAPage(t *testing.T) {
	fake := fakeWith(60, 50, 50, 50, 50, 40)
	var logs bytes.Buffer
	srv := httptest.NewServer(fake)
	defer srv.Close()
	clk := newClock()
	c, err := lbclient.New(lbclient.Options{
		HTTP: srv.Client(), BaseURL: srv.URL, PageSize: 3, Now: clk.Now,
		Sleep: clk.Sleep, Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	var skipped []int64
	got := walk(t, c, lbclient.Window{Skipped: func(s int64) { skipped = append(skipped, s) }})
	if !slices.Equal(skipped, []int64{50}) {
		t.Fatalf("skipped %v, want second 50 reported once", skipped)
	}
	if len(got) != 5 || !slices.Contains(got, "m0") || !slices.Contains(got, "m5") {
		t.Fatalf("yielded %v, want m0, three of the four at 50, and m5", got)
	}
	if !strings.Contains(logs.String(), "more listens in one second than a page") || strings.Contains(logs.String(), `"m4"`) {
		t.Fatalf("log: %s", logs.String())
	}
}

// A listen LB sends twice in one page, not at its oldest second (so no refetch deduplicates it), is yielded once:
// one identity is one listen (ADR-0006), and a full sync's count check counts what the walk yields. The same bytes
// twice (a malformed listen) are yielded once too.
func TestWalkYieldsAListenSentTwiceInAPageOnce(t *testing.T) {
	fake := fakeWith(70, 50)
	twice := lbfake.Listen(60, "twice", "A", "T")
	bad := []byte(`{"listened_at": 60, "recording_msid": 7}`)
	fake.Add("rob", twice, twice, bad, bad)
	got := walk(t, serve(t, fake, newClock(), 10), lbclient.Window{}) // one page: 70 60 60 60 60 50
	if !slices.Equal(sorted(got), []string{"m0", "m1", "malformed", "twice"}) {
		t.Fatalf("yielded %v", got)
	}
}

// A malformed listen is yielded as such, once, even in a refetched second.
func TestWalkYieldsAMalformedListenOnce(t *testing.T) {
	fake := fakeWith(60, 50)
	fake.Add("rob", []byte(`{"listened_at": 50, "recording_msid": 7}`))
	got := walk(t, serve(t, fake, newClock(), 3), lbclient.Window{}) // 60 50 50 | 50 50 (both again) | (empty)
	if !slices.Equal(sorted(got), []string{"m0", "m1", "malformed"}) {
		t.Fatalf("yielded %v", got)
	}
}

// A malformed listen whose time and msid read is deduplicated by that identity at a refetched second, not by its
// bytes: LB re-mapping it between the two requests changes them, and it would be counted (and rejected) twice.
func TestWalkYieldsARemappedMalformedListenOnce(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob") // after the queued pages it answers an empty one
	bad := func(mbid int) []byte {
		return fmt.Appendf(nil, `{"listened_at": 50, "recording_msid": "m", "track_metadata": {"artist_name": "A", `+
			`"track_name": "T", "mbid_mapping": {"recording_mbid": %d}}}`, mbid)
	}
	page := func(listens ...[]byte) lbfake.Response {
		return lbfake.Response{Status: http.StatusOK, Body: string(fmt.Appendf(nil, `{"payload":{"listens":[%s]}}`,
			bytes.Join(listens, []byte(","))))}
	}
	fake.Enqueue(page(lbfake.Listen(60, "a", "A", "T"), bad(7)), page(bad(8), lbfake.Listen(40, "c", "A", "T")))
	got := walk(t, serve(t, fake, newClock(), 2), lbclient.Window{})
	if !slices.Equal(got, []string{"a", "malformed", "c"}) {
		t.Fatalf("yielded %v, want the malformed listen once", got)
	}
}

// A listen LB sends malformed on one page and decodable on the next (at the refetched second) is yielded both ways:
// the decodable copy is never dropped as a duplicate of the malformed one, so a full sync still stores it.
func TestWalkKeepsADecodableCopyOfAMalformedListen(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob")
	bad := []byte(`{"listened_at": 50, "recording_msid": "m", "track_metadata": {"artist_name": "A", ` +
		`"track_name": "T", "mbid_mapping": {"recording_mbid": 7}}}`)
	page := func(listens ...[]byte) lbfake.Response {
		return lbfake.Response{Status: http.StatusOK, Body: string(fmt.Appendf(nil, `{"payload":{"listens":[%s]}}`,
			bytes.Join(listens, []byte(","))))}
	}
	fake.Enqueue(page(lbfake.Listen(60, "a", "A", "T"), bad), page(lbfake.Listen(50, "m", "A", "T")))
	got := walk(t, serve(t, fake, newClock(), 2), lbclient.Window{})
	if !slices.Equal(got, []string{"a", "malformed", "m"}) {
		t.Fatalf("yielded %v, want the decodable copy too", got)
	}
}

// A malformed listen carries its identity when its time and msid read (a full sync matches it to a stored listen,
// question 28), and none when its msid doesn't.
func TestWalkGivesAMalformedListensIdentity(t *testing.T) {
	fake := fakeWith(60)
	fake.Add("rob", []byte(`{"listened_at": 50, "recording_msid": "m", "track_metadata": "not an object"}`),
		[]byte(`{"listened_at": 40, "recording_msid": 7}`))
	var got []lbclient.Listen
	err := serve(t, fake, newClock(), 10).Walk(t.Context(), "rob", lbclient.Window{}, func(page []lbclient.Listen) error {
		got = append(got, page...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Identified || got[0].Malformed {
		t.Fatalf("yielded %+v", got)
	}
	if m := got[1]; !m.Malformed || !m.Identified || m.ListenedAt != 50 || m.RecordingMSID != "m" {
		t.Fatalf("malformed listen %+v, want identity 50 m", m)
	}
	if m := got[2]; !m.Malformed || m.Identified || m.ListenedAt != 0 || m.RecordingMSID != "" {
		t.Fatalf("malformed listen %+v, want no identity", m)
	}
}

// A malformed listen after a page's last known second is fetched again below that second, when the walk moves past
// it: it is still yielded once.
func TestWalkYieldsAMalformedListenOnceBelowASecond(t *testing.T) {
	fake := fakeWith(60, 40)
	fake.Add("rob", []byte(`{"listened_at": 50, "recording_msid": 7}`))
	got := walk(t, serve(t, fake, newClock(), 2), lbclient.Window{}) // 60 m | 60 m (both again) | m 40 | 40 | (empty)
	if !slices.Equal(sorted(got), []string{"m0", "m1", "malformed"}) {
		t.Fatalf("yielded %v", got)
	}
}

// A malformed listen whose listened_at reads pages like any other (ADR-0017): as the account's oldest, the walk
// still ends at an empty page instead of failing on a page with nothing else to page from; below Since it isn't
// yielded.
func TestWalkPagesByAMalformedListensTime(t *testing.T) {
	fake := fakeWith(60)
	fake.Add("rob", []byte(`{"listened_at": 50, "recording_msid": 7}`))
	got := walk(t, serve(t, fake, newClock(), 3), lbclient.Window{}) // 60 m | 60 m (again) | m (again) | (empty)
	if !slices.Equal(sorted(got), []string{"m0", "malformed"}) {
		t.Fatalf("yielded %v", got)
	}
	fake = fakeWith(60, 40)
	fake.Add("rob", []byte(`{"listened_at": 50, "recording_msid": 7}`))
	if got := walk(t, serve(t, fake, newClock(), 3), lbclient.Window{Since: 55}); !slices.Equal(got, []string{"m0"}) {
		t.Fatalf("yielded %v below Since 55", got)
	}
}

// An undecodable listen is yielded once as malformed, with its identity, at a refetched second and as the account's
// oldest listen, alone on the last page; the listens around it are yielded as ever.
func TestWalkYieldsAnUndecodableListenOnce(t *testing.T) {
	for name, bad := range undecodable(50) {
		t.Run(name, func(t *testing.T) {
			for _, stamps := range [][]int64{{60, 50, 40}, {60}} {
				fake := fakeWith(stamps...)
				fake.Add("rob", bad)
				want := []string{"bad"}
				for i := range stamps {
					want = append(want, fmt.Sprintf("m%d", i))
				}
				var got []string
				err := serve(t, fake, newClock(), 3).Walk(t.Context(), "rob", lbclient.Window{}, func(page []lbclient.Listen) error {
					for _, l := range page {
						if l.Malformed != (l.RecordingMSID == "bad") || l.Malformed && (!l.Identified || l.ListenedAt != 50) {
							t.Errorf("yielded %+v", l)
						}
						got = append(got, l.Raw.RecordingMSID+l.RecordingMSID)
					}
					return nil
				})
				if err != nil || !slices.Equal(sorted(got), want) {
					t.Errorf("beside %v: yielded %v, %v; want %v", stamps, got, err, want)
				}
			}
		})
	}
}

// A page of nothing but a listen whose time is undecodable too can't be paged from: upstream, as for any such page.
func TestWalkRefusesAPageOfAnUndecodableTime(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{\"payload\":{\"listens\":[\"\xff\"]}}"))
	})
	err := serve(t, h, newClock(), 0).Walk(t.Context(), "rob", lbclient.Window{}, func([]lbclient.Listen) error { return nil })
	if !errors.Is(err, lbclient.ErrUpstream) {
		t.Fatalf("err %v, want ErrUpstream", err)
	}
}

// fn's error ends the walk with it.
func TestWalkStopsOnTheCallbacksError(t *testing.T) {
	fake := fakeWith(30, 20, 10)
	stop := errors.New("stop")
	err := serve(t, fake, newClock(), 1).Walk(t.Context(), "rob", lbclient.Window{}, func([]lbclient.Listen) error { return stop })
	if !errors.Is(err, stop) || len(fake.Requests()) != 1 {
		t.Fatalf("err %v after %d requests", err, len(fake.Requests()))
	}
}

// A page LB shouldn't send ends the walk as upstream instead of looping: no usable listened_at, or listens at or
// after max_ts.
func TestWalkRefusesAPageItCannotPageFrom(t *testing.T) {
	for name, body := range map[string]string{
		"no listened_at": `{"payload":{"listens":[{"recording_msid":"a","track_metadata":{"artist_name":"A","track_name":"T"}}]}}`,
		"past max_ts":    string(fmt.Appendf(nil, `{"payload":{"listens":[%s]}}`, lbfake.Listen(90, "a", "A", "T"))),
	} {
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
		err := serve(t, h, newClock(), 0).Walk(t.Context(), "rob", lbclient.Window{Before: 50}, func([]lbclient.Listen) error { return nil })
		if !errors.Is(err, lbclient.ErrUpstream) {
			t.Errorf("%s: %v, want ErrUpstream", name, err)
		}
	}
}

// A page longer than the count asked for is upstream: what a longer one leaves out isn't known, so a second of more
// listens than a page would pass for whole, and its size is what bounds the memory of decoding it.
func TestWalkRefusesAPageLongerThanAskedFor(t *testing.T) {
	a, b, c := lbfake.Listen(50, "a", "A", "T"), lbfake.Listen(50, "b", "A", "T"), lbfake.Listen(50, "c", "A", "T")
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"payload":{"listens":[%s,%s,%s]}}`, a, b, c)
	})
	yielded := 0
	err := serve(t, h, newClock(), 2).Walk(t.Context(), "rob", lbclient.Window{Before: 51}, func(p []lbclient.Listen) error {
		yielded += len(p)
		return errors.New("a page was yielded")
	})
	if !errors.Is(err, lbclient.ErrUpstream) || yielded != 0 {
		t.Fatalf("err %v after yielding %d, want ErrUpstream", err, yielded)
	}
	if page, err := serve(t, h, newClock(), 3).Listens(t.Context(), "rob", 0); err != nil || len(page) != 3 {
		t.Fatalf("a page of exactly the count: %d listens, %v", len(page), err)
	}
}

// Decoding a page keeps no more than the listens asked for, however many the body holds. The good answer to the retry ends
// it there: what is measured is one such body.
func TestListensOfAnEndlessListUsesBoundedMemory(t *testing.T) {
	body := []byte(`{"payload":{"listens":[0` + strings.Repeat(",0", 4<<20) + `]}}`)
	endless := 0
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if endless++; endless == 1 {
			_, _ = w.Write(body)
			return
		}
		_, _ = w.Write([]byte(`{"payload":{"listens":[]}}`))
	})
	c := serve(t, h, newClock(), 0)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := c.Listens(t.Context(), "rob", 0)
	runtime.ReadMemStats(&after)
	if err != nil || endless != 2 {
		t.Fatalf("err %v after %d requests, want the endless page refused once", err, endless)
	}
	if mib := (after.TotalAlloc - before.TotalAlloc) >> 20; mib > 96 { // the body's buffers as they grow
		t.Fatalf("allocated %d MiB for a body of %d MiB", mib, len(body)>>20)
	}
}

// A listen at or after max_ts beside older ones is upstream too: an earlier page yielded it already (it is past
// that page's oldest second), and a full sync would count it twice and fail as count_mismatch.
func TestWalkRefusesAListenPastMaxTSBesideOlderOnes(t *testing.T) {
	fake := lbfake.New()
	fake.AddUser("rob") // no listens of its own: after the queued pages it answers an empty one
	page := func(listens ...[]byte) lbfake.Response {
		return lbfake.Response{Status: http.StatusOK, Body: string(fmt.Appendf(nil, `{"payload":{"listens":[%s]}}`,
			bytes.Join(listens, []byte(","))))}
	}
	a := lbfake.Listen(60, "a", "A", "T")
	fake.Enqueue(page(a, lbfake.Listen(50, "b", "A", "T")), page(a, lbfake.Listen(40, "c", "A", "T")))
	var got []string
	err := serve(t, fake, newClock(), 2).Walk(t.Context(), "rob", lbclient.Window{}, func(p []lbclient.Listen) error {
		for _, l := range p {
			got = append(got, l.Raw.RecordingMSID)
		}
		return nil
	})
	if !errors.Is(err, lbclient.ErrUpstream) || slices.Contains(got, "c") {
		t.Fatalf("err %v after yielding %v, want ErrUpstream before the second page is yielded", err, got)
	}
}

// What Walk yields decodes like an export line: the Raw is DecodeLB's.
func TestWalkYieldsDecodedListens(t *testing.T) {
	fake := lbfake.New()
	raw := listen.Raw{ListenedAt: "1700000000", RecordingMSID: "x", ArtistName: "A", TrackName: "T", ReleaseName: "R"}
	fake.Add("rob", lbfake.ListenJSON(raw))
	var got []lbclient.Listen
	if err := serve(t, fake, newClock(), 0).Walk(t.Context(), "rob", lbclient.Window{}, func(p []lbclient.Listen) error {
		got = append(got, p...)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Malformed || got[0].Raw.ReleaseName != "R" || got[0].Raw.ListenedAt != "1700000000" {
		t.Fatalf("got %+v", got)
	}
}

// Second 0 is the first there is: the walk ends below it instead of asking again without a bound.
func TestWalkEndsBelowSecondZero(t *testing.T) {
	fake := fakeWith(1, 0, 0)
	got := walk(t, serve(t, fake, newClock(), 3), lbclient.Window{})
	if !slices.Equal(sorted(got), []string{"m0", "m1", "m2"}) {
		t.Fatalf("yielded %v", got)
	}
	if n := len(fake.Requests()); n > 3 {
		t.Fatalf("%d requests", n)
	}
}
