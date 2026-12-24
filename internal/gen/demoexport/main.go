// Command demoexport writes a ListenBrainz export of made-up listens (synth.Demo) that end yesterday. `make screenshots`
// imports it into a fresh instance; it can fill any test instance.
package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/tilnp/cassetta/internal/synth"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: demoexport <file.zip> <ListenBrainz username>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2], time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "demoexport:", err)
		os.Exit(1)
	}
}

func run(path, username string, now time.Time) error {
	f, err := os.Create(path) //nolint:gosec // the caller's path
	if err != nil {
		return err
	}
	if err := write(f, username, now); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func write(w io.Writer, username string, now time.Time) error {
	return synth.Demo(1, now).WriteExport(w, username)
}
