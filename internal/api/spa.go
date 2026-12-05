package api

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// spa serves the built frontend: files that exist, and the shell (index.html) for every other path so client-side
// routes deep-link. A missing file under assets/ is a 404, never the shell: a stale hashed bundle must fail visibly.
type spa struct {
	files     fs.FS
	ew        *ErrorWriter
	bootstrap Bootstrap
	shell     *shell // nil when index.html can't be used; the shell then answers 500
	shellErr  error
}

// cacheImmutable is for content-hashed files: a new build has new names.
const cacheImmutable = "public, max-age=31536000, immutable"

// Bootstrap is the data the shell carries for the app's first render, as JSON in a
// <script type="application/json" id="cassetta-bootstrap"> element (no inline script, so the CSP needs no
// 'unsafe-inline'; ADR-0020).
type Bootstrap struct {
	Version string `json:"version"`
}

func newSPA(files fs.FS, bootstrap Bootstrap, ew *ErrorWriter) *spa {
	s := &spa{files: files, ew: ew, bootstrap: bootstrap}
	s.shell, s.shellErr = parseShell(files)
	return s
}

// shell is index.html split where the bootstrap element goes: before the last </head>.
type shell struct {
	before, after []byte
}

// bootstrapTmpl renders only the bootstrap element. html/template treats an application/json script as a JS context:
// the value is JSON-encoded with <, > and & escaped, so it can't close the element. The rest of index.html is written
// as is, never parsed as a template.
var bootstrapTmpl = template.Must(template.New("bootstrap").Parse(
	`<script type="application/json" id="cassetta-bootstrap">{{.}}</script>`))

var headEnd = regexp.MustCompile(`(?i)</head\s*>`)

func parseShell(files fs.FS) (*shell, error) {
	b, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("spa: read index.html: %w", err)
	}
	all := headEnd.FindAllIndex(b, -1)
	if len(all) == 0 {
		return nil, errors.New("spa: index.html has no </head>")
	}
	i := all[len(all)-1][0]
	return &shell{before: b[:i], after: b[i:]}, nil
}

func (s *spa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == "index.html" {
		s.serveShell(w, r)
		return
	}
	// A name fs.FS can't hold (e.g. invalid UTF-8 from /%FF) is a missing file, not a server error.
	if !fs.ValidPath(name) {
		s.serveMissing(w, r, name)
		return
	}
	if info, err := fs.Stat(s.files, name); err == nil && !info.IsDir() {
		s.serveFile(w, r, name, info)
		return
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrInvalid) {
		s.ew.Write(w, r, withoutPath("stat", err))
		return
	}
	s.serveMissing(w, r, name)
}

// withoutPath keeps the cause of a file system error but not the file name, which comes from the request path and
// must not be logged (ADR-0020). An error of another type may hold the name in its text, so only its type is kept.
func withoutPath(op string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("spa: %s: %w", op, pe.Err)
	}
	return fmt.Errorf("spa: %s failed (%T)", op, err)
}

// unservedHeaders are request headers http.ServeContent could answer with its own plain-text 416 or 412. Bundle
// files are small and are always sent whole.
var unservedHeaders = []string{"Range", "If-Range", "If-Match", "If-Unmodified-Since"}

// serveFile sends one file of the bundle. name is path.Clean of a rooted path and fs.FS refuses "..", so it stays
// inside the bundle; http.ServeContent is used rather than ServeFileFS, whose own ".." check on the raw URL path
// answers a plain-text 400.
func (s *spa) serveFile(w http.ResponseWriter, r *http.Request, name string, info fs.FileInfo) {
	f, err := s.files.Open(name)
	if err != nil {
		s.ew.Write(w, r, withoutPath("open", err))
		return
	}
	defer func() { _ = f.Close() }()
	content, ok := f.(io.ReadSeeker)
	if !ok {
		s.ew.Write(w, r, errors.New("spa: a bundle file is not seekable"))
		return
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", cacheImmutable) // Vite puts a content hash in every name under assets/
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	r = r.Clone(r.Context())
	for _, h := range unservedHeaders {
		r.Header.Del(h)
	}
	http.ServeContent(&problemOnError{ResponseWriter: w, r: r, ew: s.ew}, r, name, info.ModTime(), content)
}

// problemOnError turns an error status written by a library handler into the generic problem (ADR-0025) and
// drops the library's body, which may carry its error text.
type problemOnError struct {
	http.ResponseWriter
	r      *http.Request
	ew     *ErrorWriter
	failed bool
}

func (p *problemOnError) WriteHeader(code int) {
	if code < 400 {
		p.ResponseWriter.WriteHeader(code)
		return
	}
	p.failed = true
	if code >= 500 {
		// Logged at error level like any 5xx; the library's message is dropped with its body.
		p.ew.Write(p.ResponseWriter, p.r, fmt.Errorf("spa: serving a bundle file failed with status %d", code))
		return
	}
	p.ew.WriteStatus(p.ResponseWriter, p.r, code)
}

func (p *problemOnError) Write(b []byte) (int, error) {
	if p.failed {
		return len(b), nil
	}
	return p.ResponseWriter.Write(b)
}

func (p *problemOnError) Unwrap() http.ResponseWriter { return p.ResponseWriter }

// serveMissing answers a path with no file: a 404 under assets/, the shell anywhere else.
func (s *spa) serveMissing(w http.ResponseWriter, r *http.Request, name string) {
	if strings.HasPrefix(name, "assets/") {
		s.ew.WriteStatus(w, r, http.StatusNotFound)
		return
	}
	s.serveShell(w, r)
}

func (s *spa) serveShell(w http.ResponseWriter, r *http.Request) {
	if s.shellErr != nil {
		s.ew.Write(w, r, s.shellErr)
		return
	}
	var buf bytes.Buffer
	buf.Write(s.shell.before)
	if err := bootstrapTmpl.Execute(&buf, s.bootstrap); err != nil {
		s.ew.Write(w, r, fmt.Errorf("spa: render the shell: %w", err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache") // revalidate: it names the current hashed bundle
	if r.Method == http.MethodHead {
		return
	}
	buf.Write(s.shell.after)
	_, _ = w.Write(buf.Bytes())
}
