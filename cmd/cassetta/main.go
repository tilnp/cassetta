// Command cassetta is the Cassetta server and its maintenance commands.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/tilnp/cassetta/internal/version"
)

const usage = `usage: cassetta <command>

commands:
  version   print the build version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns the process exit code: 0 ok, 1 failure, 2 usage error.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage) // nothing left to report to if stderr fails
		return 2
	}
	switch args[0] {
	case "version":
		if _, err := fmt.Fprintf(stdout, "cassetta %s\n", version.String()); err != nil {
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
