// Package web embeds the built frontend: web/dist, written by `npm run build` (the Go make targets build it first).
// Only cmd/… imports this package; the api layer receives the files as an fs.FS.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built bundle (index.html and assets/).
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // dist is embedded above; it always exists
	}
	return sub
}
