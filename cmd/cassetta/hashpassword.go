package main

import (
	"fmt"
	"io"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// hashPassword prints the argon2id hash of a password for CASSETTA_ADMIN_PASSWORD_HASH (ADR-0015): exit 0 with the
// PHC string on stdout, 1 when the password is refused or can't be read, 2 on a usage error. The password comes from
// standard input, never an argument (arguments end up in shell history and the process list): on a terminal it is
// asked for twice without echo; from a pipe the first line is read. Messages never show it.
func hashPassword(args []string, in passwordInput, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "hash-password takes no arguments: it reads the password from standard input\n\n%s", usage)
		return 2
	}
	pw, err := askPassword(in, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta hash-password: %v\n", err)
		return 1
	}
	h, err := password.New(pw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta hash-password: %v\n", err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, h.Encode()); err != nil {
		return 1
	}
	return 0
}
