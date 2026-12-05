package api

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// spa serves the built frontend: files that exist, and the shell (index.html) for every other path so client-side
// routes deep-link. A missing file under assets/ is a 404, never the shell: a stale hashed bundle must fail visibly.
type spa struct {
	files     fs.FS
	ew        *ErrorWriter
	bootstrap Bootstrap
	shell     *template.Template // nil when index.html can't be used; the shell then answers 500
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

// parseShell turns index.html into an html/template that adds the bootstrap element before </head>. Braces already
// in the file are escaped first, so only the injected action is a template action. html/template treats an
// application/json script as a JS context: the value is JSON-encoded with <, > and & escaped, so it can't close the
// element.
func parseShell(files fs.FS) (*template.Template, error) {
	b, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, fmt.Errorf("spa: read index.html: %w", err)
	}
	src := strings.ReplaceAll(string(b), "{{", `{{"{{"}}`)
	i := strings.LastIndex(src, "</head>")
	if i < 0 {
		return nil, errors.New("spa: index.html has no </head>")
	}
	src = src[:i] + `<script type="application/json" id="cassetta-bootstrap">{{.}}</script>` + src[i:]
	t, err := template.New("shell").Parse(src)
	if err != nil {
		return nil, fmt.Errorf("spa: parse index.html: %w", err)
	}
	return t, nil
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
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", cacheImmutable) // Vite puts a content hash in every name under assets/
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, s.files, name) //nolint:gosec // name is path.Clean of a rooted path, and fs.FS refuses ".."
		return
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrInvalid) {
		s.ew.Write(w, r, err)
		return
	}
	s.serveMissing(w, r, name)
}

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
	if err := s.shell.Execute(&buf, s.bootstrap); err != nil {
		s.ew.Write(w, r, fmt.Errorf("spa: render the shell: %w", err))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache") // revalidate: it names the current hashed bundle
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(buf.Bytes())
}
