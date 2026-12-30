// Package lbfake is a fake ListenBrainz API for tests (ADR-0017): the two endpoints a sync reads, with LB's paging
// rules (newest first, exclusive max_ts and min_ts that may not come together, count 25 by default and at most
// 1,000), its rate-limit headers, and responses queued on demand (429s, failures). Go tests reach it through an
// injected client; the e2e build serves it to Playwright (ADR-0020).
package lbfake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/tilnp/cassetta/internal/domain/listen"
)

// LB's page sizes.
const (
	DefaultCount = 25
	MaxCount     = 1000
)

// Response is a queued answer.
type Response struct {
	Status int
	Header http.Header
	Body   string
}

// HTMLPage is what LB sends now and then instead of JSON, with status 200 (ADR-0017): a page that wants to check the
// browser. text is somewhere in it, for a test to look for.
func HTMLPage(text string) Response {
	return Response{
		Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}},
		Body: "<!DOCTYPE html>\n<html><head><title>Verifying your browser</title><script>" + text + "</script></head></html>\n",
	}
}

// Request is a logged request.
type Request struct {
	Path      string
	Query     url.Values
	UserAgent string
}

type item struct {
	ts   int64
	json []byte
}

// Server is the fake. Safe for concurrent use.
type Server struct {
	mu        sync.Mutex
	users     map[string][]item // newest first; equal seconds keep their order of addition
	counts    map[string]int64  // a listen-count other than the number of listens
	queue     []Response
	requests  []Request
	remaining int // X-RateLimit-Remaining on normal answers
	resetIn   int // X-RateLimit-Reset-In on normal answers
}

// New returns an empty fake: no users.
func New() *Server {
	return &Server{users: map[string][]item{}, counts: map[string]int64{}, remaining: 29, resetIn: 10}
}

// AddUser makes user known, with no listens.
func (s *Server) AddUser(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[user]; !ok {
		s.users[user] = nil
	}
}

// Add adds listen objects to user (who becomes known). A listen's listened_at orders it; one the fake can't read
// as a number counts as second 0.
func (s *Server) Add(user string, listens ...[]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.users[user]
	for _, l := range listens {
		var head struct {
			ListenedAt json.Number `json:"listened_at"`
		}
		_ = json.Unmarshal(l, &head)
		f, _ := head.ListenedAt.Float64()
		list = append(list, item{ts: int64(f), json: bytes.Clone(l)})
	}
	slices.SortStableFunc(list, func(a, b item) int { return compareDesc(a.ts, b.ts) })
	s.users[user] = list
}

// Remove deletes user's listens for which drop returns true (as deleting them on LB would).
func (s *Server) Remove(user string, drop func(listenJSON []byte) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[user] = slices.DeleteFunc(s.users[user], func(i item) bool { return drop(i.json) })
}

func compareDesc(a, b int64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}

// SetCount makes listen-count answer n for user instead of the number of listens.
func (s *Server) SetCount(user string, n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[user] = n
}

// SetRemaining sets the X-RateLimit-Remaining and X-RateLimit-Reset-In of normal answers.
func (s *Server) SetRemaining(remaining, resetIn int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remaining, s.resetIn = remaining, resetIn
}

// Enqueue queues answers for the next requests, in order, before the fake answers normally again.
func (s *Server) Enqueue(r ...Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, r...)
}

// Queued is how many queued answers the fake hasn't sent yet.
func (s *Server) Queued() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

// Requests returns the requests so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// ServeHTTP answers GET /1/user/{user}/listens and GET /1/user/{user}/listen-count.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, Request{Path: r.URL.Path, Query: r.URL.Query(), UserAgent: r.UserAgent()})
	if len(s.queue) > 0 {
		q := s.queue[0]
		s.queue = s.queue[1:]
		for k, v := range q.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(q.Status)
		_, _ = w.Write([]byte(q.Body))
		return
	}
	w.Header().Set("X-RateLimit-Limit", "30")
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(s.remaining))
	w.Header().Set("X-RateLimit-Reset-In", strconv.Itoa(s.resetIn))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /1/user/{user}/listens", s.listens)
	mux.HandleFunc("GET /1/user/{user}/listen-count", s.listenCount)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { lbError(w, http.StatusNotFound, "not found") })
	mux.ServeHTTP(w, r)
}

func (s *Server) user(w http.ResponseWriter, r *http.Request) ([]item, bool) {
	list, ok := s.users[r.PathValue("user")]
	if !ok {
		lbError(w, http.StatusNotFound, "Cannot find user")
	}
	return list, ok
}

func (s *Server) listens(w http.ResponseWriter, r *http.Request) {
	list, ok := s.user(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Has("max_ts") && q.Has("min_ts") {
		lbError(w, http.StatusBadRequest, "You may only specify max_ts or min_ts, not both.")
		return
	}
	maxTS, okMax := param(q, "max_ts", -1)
	minTS, okMin := param(q, "min_ts", -1)
	count, okCount := param(q, "count", DefaultCount)
	if !okMax || !okMin || !okCount || count <= 0 {
		lbError(w, http.StatusBadRequest, "Invalid parameter")
		return
	}
	count = min(count, MaxCount)
	out := make([]json.RawMessage, 0, count)
	for _, it := range list {
		if len(out) == int(count) {
			break
		}
		if maxTS >= 0 && it.ts >= maxTS || minTS >= 0 && it.ts <= minTS {
			continue
		}
		out = append(out, it.json)
	}
	writeJSON(w, map[string]any{"payload": map[string]any{
		"count": len(out), "user_id": r.PathValue("user"), "listens": out,
	}})
}

func (s *Server) listenCount(w http.ResponseWriter, r *http.Request) {
	list, ok := s.user(w, r)
	if !ok {
		return
	}
	n, set := s.counts[r.PathValue("user")]
	if !set {
		n = int64(len(list))
	}
	writeJSON(w, map[string]any{"payload": map[string]any{"count": n}})
}

// param reads an integer query parameter; def when absent.
func param(q url.Values, name string, def int64) (int64, bool) {
	if !q.Has(name) {
		return def, true
	}
	n, err := strconv.ParseInt(q.Get(name), 10, 64)
	return n, err == nil
}

func lbError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": status, "error": msg})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Listen is a minimal listen object: listened_at, a recording msid and the names.
func Listen(ts int64, msid, artist, track string) []byte {
	return ListenJSON(listen.Raw{
		ListenedAt: json.Number(strconv.FormatInt(ts, 10)), RecordingMSID: msid,
		ArtistName: artist, TrackName: track,
	})
}

// SizedListen is a listen whose submitted track_metadata (the names and additional_info) is size bytes of compact
// JSON, filled up by an additional_info member Cassetta doesn't read; size must hold the names. mapping is its
// mbid_mapping, which is not part of the submitted size ("" for none).
func SizedListen(ts int64, msid, artist, track string, size int, mapping string) []byte {
	submitted := fmt.Sprintf(`"artist_name":%q,"track_name":%q,"additional_info":{"comment":`, artist, track)
	submitted += `"` + strings.Repeat("x", size-len(submitted)-len(`{""}}`)) + `"}`
	if mapping != "" {
		submitted += `,"mbid_mapping":` + mapping
	}
	return fmt.Appendf(nil, `{"listened_at":%d,"recording_msid":%q,"track_metadata":{%s}}`, ts, msid, submitted)
}

// ListenJSON writes r as LB's API does; empty fields are left out, and listened_at is r.ListenedAt's literal.
func ListenJSON(r listen.Raw) []byte {
	info := map[string]any{}
	if len(r.ArtistNames) > 0 {
		info["artist_names"] = r.ArtistNames
	}
	if r.ReleaseArtistName != "" {
		info["release_artist_name"] = r.ReleaseArtistName
	}
	if r.ReleaseGroupMBID != "" {
		info["release_group_mbid"] = r.ReleaseGroupMBID
	}
	if r.DurationMS != 0 {
		info["duration_ms"] = r.DurationMS
	}
	tm := map[string]any{"artist_name": r.ArtistName, "track_name": r.TrackName, "additional_info": info}
	if r.ReleaseName != "" {
		tm["release_name"] = r.ReleaseName
	}
	if m := r.Mapping; m.RecordingMBID != "" || len(m.MBArtists) > 0 || m.ReleaseMBID != "" {
		mapping := map[string]any{"recording_mbid": m.RecordingMBID}
		if m.ReleaseMBID != "" {
			mapping["release_mbid"] = m.ReleaseMBID
		}
		if m.CAAReleaseMBID != "" {
			mapping["caa_release_mbid"] = m.CAAReleaseMBID
		}
		if len(m.ArtistMBIDs) > 0 {
			mapping["artist_mbids"] = m.ArtistMBIDs
		}
		if len(m.MBArtists) > 0 {
			mapping["artists"] = m.MBArtists
		}
		tm["mbid_mapping"] = mapping
	}
	l := map[string]any{"recording_msid": r.RecordingMSID, "track_metadata": tm}
	if r.ListenedAt != "" {
		l["listened_at"] = r.ListenedAt
	}
	if r.InsertedAt != 0 {
		l["inserted_at"] = r.InsertedAt
	}
	b, err := json.Marshal(l)
	if err != nil {
		panic(err) // maps of strings, numbers and lists always encode
	}
	return b
}
