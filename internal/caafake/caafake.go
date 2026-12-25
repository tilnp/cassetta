// Package caafake is a fake Cover Art Archive for tests (ADR-0022): a release's front cover behind the archive's two
// redirects, answers queued on demand (429s, failures, broken pictures) and pictures held back. Go tests reach it through
// an injected client; the e2e build serves it to Playwright (ADR-0020).
package caafake

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"slices"
	"strconv"
	"sync"
)

// Response is a queued answer.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
	CutOff bool // the connection breaks after half of Body
}

// Request is a logged request; MBID and Size are set when it asked for a cover (not for a redirect's target).
type Request struct {
	Path      string
	MBID      string
	Size      int
	UserAgent string
}

// Server is the fake. Safe for concurrent use.
type Server struct {
	mux *http.ServeMux

	mu       sync.Mutex
	covers   map[string]bool
	all      bool // every release has a cover
	down     bool // every request for a cover is a 503
	queue    []Response
	requests []Request
	held     chan struct{} // not nil: pictures wait until it is closed
}

// New returns a fake without covers.
func New() *Server {
	s := &Server{covers: map[string]bool{}, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /release/{mbid}/{front}", s.front)
	s.mux.HandleFunc("GET /download/{mbid}/{size}", func(w http.ResponseWriter, r *http.Request) {
		s.log(r, "", 0)
		//nolint:gosec // a path of the fake's own
		http.Redirect(w, r, "/items/"+r.PathValue("mbid")+"/"+r.PathValue("size"), http.StatusFound)
	})
	s.mux.HandleFunc("GET /items/{mbid}/{size}", s.picture)
	return s
}

// AddCover gives a release a cover: Picture(mbid, size).
func (s *Server) AddCover(mbid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.covers[mbid] = true
}

// RemoveCover takes a release's cover away.
func (s *Server) RemoveCover(mbid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.covers, mbid)
}

// CoverEverything gives every release a cover.
func (s *Server) CoverEverything() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = true
}

// SetDown takes the archive down (every request for a cover is a 503 with Retry-After: 1) or brings it back.
func (s *Server) SetDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// Enqueue queues answers for the next requests for a cover, in order, before the fake answers normally again.
func (s *Server) Enqueue(r ...Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, r...)
}

// Hold keeps every picture back until the returned function is called.
func (s *Server) Hold() (release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held := make(chan struct{})
	s.held = held
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.held == held {
			s.held = nil
		}
		close(held)
	})
}

// Requests returns the requests so far, the redirects' included.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Fronts counts the requests for a cover, without the redirects'.
func (s *Server) Fronts() int {
	n := 0
	for _, r := range s.Requests() {
		if r.MBID != "" {
			n++
		}
	}
	return n
}

// ServeHTTP answers GET /release/{mbid}/front-{250|500|1200} and what it redirects to.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) log(r *http.Request, mbid string, size int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, Request{Path: r.URL.Path, MBID: mbid, Size: size, UserAgent: r.UserAgent()})
}

// sizes are the thumbnails the archive has, by the last part of a cover's path.
var sizes = map[string]int{"front-250": 250, "front-500": 500, "front-1200": 1200}

// front is the archive's own answer: a queued one, else a redirect to archive.org, or a 404 without a cover.
func (s *Server) front(w http.ResponseWriter, r *http.Request) {
	mbid, size := r.PathValue("mbid"), sizes[r.PathValue("front")]
	s.log(r, mbid, size)
	s.mu.Lock()
	var queued *Response
	down := s.down
	if !down && len(s.queue) > 0 {
		queued, s.queue = &s.queue[0], s.queue[1:]
	}
	known := s.all || s.covers[mbid]
	s.mu.Unlock()
	switch {
	case down:
		w.Header().Set("Retry-After", "1")
		http.Error(w, "503 Service Unavailable", http.StatusServiceUnavailable)
	case queued != nil:
		queued.write(w)
	case size == 0 || !known:
		http.Error(w, "404 Not Found", http.StatusNotFound)
	default:
		//nolint:gosec // a path of the fake's own
		http.Redirect(w, r, "/download/"+mbid+"/"+strconv.Itoa(size), http.StatusTemporaryRedirect)
	}
}

func (q *Response) write(w http.ResponseWriter) {
	for k, v := range q.Header {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(q.Body)))
	w.WriteHeader(q.Status)
	if q.CutOff {
		_, _ = w.Write(q.Body[:len(q.Body)/2])
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}
	_, _ = w.Write(q.Body)
}

// picture is the storage host's answer.
func (s *Server) picture(w http.ResponseWriter, r *http.Request) {
	size, err := strconv.Atoi(r.PathValue("size"))
	if err != nil || size < 1 || size > 1200 {
		http.NotFound(w, r)
		return
	}
	s.log(r, "", 0)
	s.mu.Lock()
	held := s.held
	s.mu.Unlock()
	if held != nil {
		select {
		case <-held:
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(Picture(r.PathValue("mbid"), size))
}

// Picture is a release's made-up cover, a size × size JPEG: two colours of the MBID's own, blended.
func Picture(mbid string, size int) []byte {
	h := fnv.New64a()
	_, _ = h.Write([]byte(mbid))
	var c [8]byte
	h.Sum(c[:0])
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			at := x + y // 0 at the top left, 2 × size at the bottom right
			mix := func(from, to byte) byte {
				return byte((int(from)*(2*size-at) + int(to)*at) / (2 * size) & 0xff)
			}
			img.SetRGBA(x, y, color.RGBA{R: mix(c[0], c[3]), G: mix(c[1], c[4]), B: mix(c[2], c[5]), A: 0xff})
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, nil); err != nil {
		panic(err) // a bytes.Buffer never fails
	}
	return out.Bytes()
}
