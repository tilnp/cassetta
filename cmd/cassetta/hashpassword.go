package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// maxPasswordLine bounds what is read from a pipe: the longest spelling of the longest password and a CRLF.
const maxPasswordLine = password.MaxBytes + 2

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

var errTooLong = fmt.Errorf("the password is longer than %d characters", password.MaxChars)

// checkPassword applies the length rules to the characters of the password's normalized form, which is what
// password.New hashes (NFC, ADR-0015). The messages are fixed text: none names a character of the password.
func checkPassword(pw string) error {
	n, err := password.Chars(pw)
	switch {
	case errors.Is(err, password.ErrNotUTF8):
		return errors.New("the password is not valid UTF-8")
	case errors.Is(err, password.ErrUnassigned):
		return fmt.Errorf("the password has a character Unicode %s does not assign", password.UnicodeVersion)
	case errors.Is(err, password.ErrLongMarkRun):
		return errors.New("the password has more than 30 combining marks in a row")
	case err != nil:
		return errors.New("the password can't be normalized")
	case n == 0:
		return errors.New("the password is empty")
	case n < password.MinChars:
		return fmt.Errorf("the password is shorter than %d characters", password.MinChars)
	case n > password.MaxChars:
		return errTooLong
	}
	return nil
}
