package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// Password length limits of hash-password, in characters (Unicode code points): NIST SP 800-63B-4's minimum for a
// single-factor password, and the login request's maximum (ADR-0015 amendment).
const (
	minPasswordChars = 15
	maxPasswordChars = 1024
)

// maxPasswordLine bounds what is read from a pipe: the longest password in UTF-8 and a CRLF.
const maxPasswordLine = 4*maxPasswordChars + 2

// passwordInput is standard input: a terminal reads without echo, anything else is read as a stream.
type passwordInput interface {
	io.Reader
	IsTerminal() bool
	ReadPassword() ([]byte, error)
}

// stdinInput is the process's standard input.
type stdinInput struct{ *os.File }

func (s stdinInput) IsTerminal() bool { return term.IsTerminal(int(s.Fd())) } //nolint:gosec // a file descriptor fits in an int

func (s stdinInput) ReadPassword() ([]byte, error) { return term.ReadPassword(int(s.Fd())) } //nolint:gosec // as above

// hashPassword prints the argon2id hash of a password for CASSETTA_ADMIN_PASSWORD_HASH (ADR-0015): exit 0 with the
// PHC string on stdout, 1 when the password is refused or can't be read, 2 on a usage error. The password comes from
// standard input, never an argument (arguments end up in shell history and the process list): on a terminal it is
// asked for twice without echo; from a pipe the first line is read. Messages never show it.
func hashPassword(args []string, in passwordInput, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintf(stderr, "hash-password takes no arguments: it reads the password from standard input\n\n%s", usage)
		return 2
	}
	pw, err := readPassword(in, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cassetta hash-password: %v\n", err)
		return 1
	}
	if err := checkPassword(pw); err != nil {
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

var errMismatch = errors.New("the two entries differ")

// readPassword asks a terminal twice; from anything else it reads the first line, without its line ending.
func readPassword(in passwordInput, stderr io.Writer) (string, error) {
	if !in.IsTerminal() {
		return readLine(in)
	}
	first, err := prompt(in, stderr, "Password: ")
	if err != nil {
		return "", err
	}
	second, err := prompt(in, stderr, "Repeat: ")
	if err != nil {
		return "", err
	}
	if !bytes.Equal(first, second) {
		return "", errMismatch
	}
	return string(first), nil
}

func prompt(in passwordInput, stderr io.Writer, label string) ([]byte, error) {
	_, _ = fmt.Fprint(stderr, label)
	b, err := in.ReadPassword()
	_, _ = fmt.Fprintln(stderr) // the newline the user typed isn't echoed
	if err != nil {
		return nil, errors.New("reading the password from the terminal failed")
	}
	return b, nil
}

// readLine reads up to the first '\n' (or the end), dropping "\n" or "\r\n". A line longer than any acceptable
// password is refused without reading the rest.
func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReaderSize(io.LimitReader(r, maxPasswordLine+1), maxPasswordLine+1).ReadSlice('\n')
	switch {
	case errors.Is(err, io.EOF):
	case errors.Is(err, bufio.ErrBufferFull):
		return "", errTooLong
	case err != nil:
		return "", errors.New("reading the password from standard input failed")
	}
	if len(line) > maxPasswordLine {
		return "", errTooLong
	}
	line = bytes.TrimSuffix(line, []byte("\n"))
	if len(line) > 0 && line[len(line)-1] == '\r' && err == nil {
		line = line[:len(line)-1] // a CRLF line ending
	}
	return string(line), nil
}

var errTooLong = fmt.Errorf("the password is longer than %d characters", maxPasswordChars)

// checkPassword applies the length rules; the password is hashed as typed, without normalization.
func checkPassword(pw string) error {
	if !utf8.ValidString(pw) {
		return errors.New("the password is not valid UTF-8")
	}
	switch n := utf8.RuneCountInString(pw); {
	case n == 0:
		return errors.New("the password is empty")
	case n < minPasswordChars:
		return fmt.Errorf("the password is shorter than %d characters", minPasswordChars)
	case n > maxPasswordChars:
		return errTooLong
	}
	return nil
}
