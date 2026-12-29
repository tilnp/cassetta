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

var errMismatch = errors.New("the two entries differ")

// askPassword reads a new password and checks it (password.Check). It comes from standard input, never an argument (arguments end up in shell
// history and the process list): on a terminal it is asked for twice without echo; from a pipe the first line is read. No error shows it.
func askPassword(in passwordInput, stderr io.Writer) (string, error) {
	pw, err := readPassword(in, stderr)
	if err != nil {
		return "", err
	}
	if err := password.Check(pw); err != nil {
		return "", err
	}
	return pw, nil
}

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
		return "", password.ErrTooLong
	case err != nil:
		return "", errors.New("reading the password from standard input failed")
	}
	if len(line) > maxPasswordLine {
		return "", password.ErrTooLong
	}
	line = bytes.TrimSuffix(line, []byte("\n"))
	if len(line) > 0 && line[len(line)-1] == '\r' && err == nil {
		line = line[:len(line)-1] // a CRLF line ending
	}
	return string(line), nil
}
