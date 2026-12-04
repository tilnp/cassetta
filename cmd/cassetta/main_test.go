package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestRunVersionPrintsVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
	if got := out.String(); got != "cassetta dev\n" {
		t.Fatalf("stdout = %q, want %q", got, "cassetta dev\n")
	}
}

func TestRunWithoutCommandPrintsUsageAndFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte("usage: cassetta <command>")) {
		t.Fatalf("stderr = %q, want usage", errOut.String())
	}
}

func TestRunUnknownCommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"nope"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !bytes.Contains(errOut.Bytes(), []byte(`unknown command "nope"`)) {
		t.Fatalf("stderr = %q, want unknown-command message", errOut.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestRunVersionFailsWhenStdoutFails(t *testing.T) {
	var errOut bytes.Buffer
	if code := run([]string{"version"}, failingWriter{}, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}
