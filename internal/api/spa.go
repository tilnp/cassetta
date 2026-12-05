package api

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// spa serves the built frontend: files that exist, and the shell (index.html) for every other path so client-side
// routes deep-link. A missing file under assets/ is a 404, never the shell: a stale hashed bundle must fail visibly.
type spa struct {
	files fs.FS
	ew    *ErrorWriter
}

func (s *spa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == "index.html" {
		s.serveShell(w, r)
		return
	}
	if info, err := fs.Stat(s.files, name); err == nil && !info.IsDir() {
		http.ServeFileFS(w, r, s.files, name) //nolint:gosec // name is path.Clean of a rooted path, and fs.FS refuses ".."
		return
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.ew.Write(w, r, err)
		return
	}
	if strings.HasPrefix(name, "assets/") {
		s.ew.WriteStatus(w, r, http.StatusNotFound)
		return
	}
	s.serveShell(w, r)
}

func (s *spa) serveShell(w http.ResponseWriter, r *http.Request) {
	b, err := fs.ReadFile(s.files, "index.html")
	if err != nil {
		s.ew.Write(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(b)
}
