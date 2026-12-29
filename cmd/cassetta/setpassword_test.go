package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/password"
	"github.com/tilnp/cassetta/internal/joblock"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
)

const newPassword = "a new password, for the tests"

// Two commands of this test binary only, to be another process (commandProcess): each holds something of the data directory's until its
// standard input ends, after saying "held".
func init() {
	hold := func(take func(dir string) (release func() error, err error)) func([]string, io.Writer, io.Writer) int {
		return func(_ []string, stdout, stderr io.Writer) int {
			release, err := take(os.Getenv("CASSETTA_DATA_DIR"))
			if err != nil {
				_, _ = fmt.Fprintln(stderr, err)
				return 1
			}
			_, _ = fmt.Fprintln(stdout, "held")
			_, _ = io.Copy(io.Discard, os.Stdin)
			_ = release()
			return 0
		}
	}
	extraCommands["test-hold-lock"] = hold(func(dir string) (func() error, error) { return joblock.New(dir).TryAcquire() })
	extraCommands["test-hold-writer"] = hold(func(dir string) (func() error, error) {
		db, err := sqlite.Open(context.Background(), dir+"/"+dbFile)
		if err != nil {
			return nil, err
		}
		tx, err := db.Write.BeginTx(context.Background(), nil) // an immediate one
		if err != nil {
			return nil, err
		}
		return func() error { return errors.Join(tx.Rollback(), db.Close()) }, nil
	})
}

// holding runs one of the two commands and returns how to end it.
func holding(t *testing.T, command, dir string) (release func()) {
	t.Helper()
	cmd := commandProcess(t, command, dir)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(out).ReadString('\n'); line != "held\n" {
		t.Fatalf("the other process: %q, %v", line, err)
	}
	release = sync.OnceFunc(func() { _ = in.Close(); _ = cmd.Wait() }) // a timer and the cleanup may both call it
	t.Cleanup(release)
	return release
}

func runSetPassword(t *testing.T, dir string, in passwordInput, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	t.Setenv("CASSETTA_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	code = setPassword(args, in, &out, &errOut)
	return code, out.String(), errOut.String()
}

// passwordRows are the password's two settings and the number of sessions, as text.
func passwordRows(t *testing.T, dir string) string {
	t.Helper()
	return oneValue(t, `SELECT coalesce((SELECT value FROM settings WHERE key = 'admin_password_hash'), 'none') || ' ' ||
		coalesce((SELECT value FROM settings WHERE key = 'admin_credential'), 'none') || ' ' || (SELECT count(*) FROM sessions)`, dir)
}

// assertStored checks that newPassword is the stored password, hashed with the default parameters, with its fingerprint and no session.
func assertStored(t *testing.T, dir string) password.Hash {
	t.Helper()
	rows := strings.Split(passwordRows(t, dir), " ")
	h, err := password.Parse(strings.Trim(rows[0], `"`))
	if err != nil || h.Params() != password.Default || !h.Verify(newPassword) {
		t.Fatalf("the stored hash (%v) isn't the new password's", err)
	}
	if rows[1] != `"`+h.Fingerprint()+`"` || rows[2] != "0" {
		t.Fatalf("fingerprint %s and %s sessions, want the hash's and none", rows[1], rows[2])
	}
	return h
}

const (
	aSession = `INSERT INTO sessions (token_hash, created_at, expires_at, last_seen_at) VALUES (randomblob(32), 1, 2, 1)`
	oldRows  = `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '"old"'), ('admin_credential', '"old"')`
)

// set-password works on whatever is stored (ADR-0015): nothing yet, another password, or a damaged hash, which it repairs.
func TestSetPassword(t *testing.T) {
	for name, stmts := range map[string][]string{
		"a new installation":     nil,
		"another password":       {oldRows, aSession, aSession},
		"a damaged hash":         {`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '{'), ('admin_credential', '"old"')`, aSession},
		"a lost hash":            {`INSERT INTO settings (key, value) VALUES ('admin_credential', '"old"')`, aSession},
		"no trace of a password": {`INSERT INTO accounts (lb_username, created_at, is_current) VALUES ('rob', 1, 1)`},
	} {
		t.Run(name, func(t *testing.T) {
			dir := checkDir(t, stmts...)
			code, out, errOut := runSetPassword(t, dir, pipe(newPassword+"\n"))
			if code != 0 || errOut != "" || !strings.Contains(out, "signed out") {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
			}
			h := assertStored(t, dir)
			for _, secret := range []string{newPassword, h.Encode(), h.Fingerprint()} {
				if strings.Contains(out, secret) {
					t.Errorf("the output holds the password, its hash or its fingerprint: %q", out)
				}
			}
		})
	}
}

func TestSetPasswordAsksATerminalTwice(t *testing.T) {
	dir := checkDir(t)
	code, _, errOut := runSetPassword(t, dir, &fakeInput{terminal: true, entries: []string{newPassword, newPassword}})
	if code != 0 || !strings.Contains(errOut, "Password: ") || !strings.Contains(errOut, "Repeat: ") || strings.Contains(errOut, newPassword) {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	assertStored(t, dir)
}

// asked fails the test when a password is read: the command must refuse before it asks for one.
type asked struct{ t *testing.T }

func (a asked) Read([]byte) (int, error) { a.t.Error("the password was read"); return 0, io.EOF }
func (a asked) IsTerminal() bool         { return true }
func (a asked) ReadPassword() ([]byte, error) {
	a.t.Error("the password was asked for")
	return nil, io.EOF
}

// Without this version's database nothing is made or changed, and no password is asked for in vain.
func TestSetPasswordRefusals(t *testing.T) {
	empty := t.TempDir()
	if code, out, errOut := runSetPassword(t, empty, asked{t}); code != 1 || out != "" || !strings.Contains(errOut, "no database") || !strings.Contains(errOut, "start Cassetta once") {
		t.Errorf("no database: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Errorf("%d files made in an empty data directory", len(entries))
	}
	if code, out, errOut := runSetPassword(t, v5DataDir(t), asked{t}); code != 1 || out != "" || !strings.Contains(errOut, "cassetta serve") {
		t.Errorf("an older schema: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	newer := checkDir(t, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1)")
	if code, out, errOut := runSetPassword(t, newer, asked{t}); code != 1 || out != "" || !strings.Contains(errOut, "newer") {
		t.Errorf("a newer schema: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := runSetPassword(t, empty, asked{t}, "hunter2hunter2hunter2"); code != 2 || !strings.Contains(errOut, "usage") || strings.Contains(errOut, "hunter2") {
		t.Errorf("an argument: exit %d, stderr %q", code, errOut)
	}
	t.Setenv("CASSETTA_LOG_LEVEL", "loud")
	if code, _, errOut := runSetPassword(t, empty, asked{t}); code != 1 || !strings.Contains(errOut, "configuration") {
		t.Errorf("an invalid configuration: exit %d, stderr %q", code, errOut)
	}
}

func TestSetPasswordRefusesABadPassword(t *testing.T) {
	dir := checkDir(t, oldRows, aSession)
	before := passwordRows(t, dir)
	for name, in := range map[string]*fakeInput{
		"too short":  pipe("secretpw\n"),
		"empty":      pipe(""),
		"unassigned": pipe("secretpw long enough \u0378\n"),
		"mismatch":   {terminal: true, entries: []string{"secretpw one entry", "secretpw another one"}},
	} {
		code, out, errOut := runSetPassword(t, dir, in)
		if code != 1 || out != "" || !strings.HasPrefix(errOut[strings.LastIndex(strings.TrimSpace(errOut), "\n")+1:], "cassetta set-password: ") ||
			strings.Contains(errOut, "secretpw") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
	if got := passwordRows(t, dir); got != before {
		t.Errorf("stored %s, want what was there", got)
	}
}

func shortWait(t *testing.T, d time.Duration) {
	t.Helper()
	old := setPasswordWait
	setPasswordWait = d
	t.Cleanup(func() { setPasswordWait = old })
}

// A job in another process, which is where the server is, holds the job lock (ADR-0017): a password stored during a restore would be lost
// with the database that is replaced. The command gives up, says so and changes nothing.
func TestSetPasswordGivesUpWhileAJobRuns(t *testing.T) {
	shortWait(t, 300*time.Millisecond)
	dir := checkDir(t, oldRows, aSession)
	before := passwordRows(t, dir)
	release := holding(t, "test-hold-lock", dir)
	code, out, errOut := runSetPassword(t, dir, pipe(newPassword+"\n"))
	if code != 1 || out != "" || !strings.Contains(errOut, "nothing was changed") || !strings.Contains(errOut, "restore") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := passwordRows(t, dir); got != before {
		t.Errorf("stored %s, want what was there", got)
	}
	release()
	if code, _, errOut := runSetPassword(t, dir, pipe(newPassword+"\n")); code != 0 {
		t.Errorf("after the job: exit %d, stderr %q", code, errOut)
	}
	if free, err := joblock.New(dir).TryAcquire(); err != nil {
		t.Errorf("the command kept the job lock: %v", err)
	} else {
		_ = free()
	}
}

func TestSetPasswordWaitsForAShortJob(t *testing.T) {
	dir := checkDir(t)
	release := holding(t, "test-hold-lock", dir)
	time.AfterFunc(time.Second, release)
	if code, _, errOut := runSetPassword(t, dir, pipe(newPassword+"\n")); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	assertStored(t, dir)
}

// Another process can hold SQLite's write lock without the job lock: the server's own short writes, or an operator's sqlite3.
func TestSetPasswordAndTheWriter(t *testing.T) {
	shortWait(t, time.Millisecond) // SQLite's own wait for a lock comes first
	dir := checkDir(t, oldRows, aSession)
	before := passwordRows(t, dir)
	release := holding(t, "test-hold-writer", dir)
	if code, out, errOut := runSetPassword(t, dir, pipe(newPassword+"\n")); code != 1 || out != "" || !strings.Contains(errOut, "busy") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := passwordRows(t, dir); got != before {
		t.Errorf("stored %s, want what was there", got)
	}
	setPasswordWait = 30 * time.Second
	time.AfterFunc((sqlite.BusyTimeoutMS+500)*time.Millisecond, release) // longer than one of SQLite's waits
	if code, _, errOut := runSetPassword(t, dir, pipe(newPassword+"\n")); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	assertStored(t, dir)
}

// The hash never goes into a file that others can read: a database of 0.6, or a copy that was put back, may be one until serve starts.
func TestSetPasswordMakesTheDatabasePrivate(t *testing.T) {
	path := func(dir string) string { return filepath.Join(dir, dbFile) }
	dir := checkDir(t)
	if err := os.Chmod(path(dir), 0o644); err != nil { //nolint:gosec // what the command must change
		t.Fatal(err)
	}
	if code, _, errOut := runSetPassword(t, dir, pipe(newPassword+"\n")); code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if fi, err := os.Stat(path(dir)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v; want 0600", fi.Mode(), err)
	}
	defer func(f func(bool, string) error) { makePrivate = f }(makePrivate)
	before, seen := passwordRows(t, dir), ""
	makePrivate = func(bool, string) error {
		seen = passwordRows(t, dir)
		return errors.New("sqlite: cassetta.db: operation not permitted")
	}
	code, _, errOut := runSetPassword(t, dir, pipe(newPassword+"\n"))
	if code != 0 || !strings.Contains(errOut, "warning: "+notPrivate+": sqlite: cassetta.db: operation not permitted\n") {
		t.Errorf("a file system without modes: exit %d, stderr %q", code, errOut)
	}
	if seen != before {
		t.Error("the new hash was stored before the files were made private")
	}
	assertStored(t, dir)
}

func TestUsageListsSetPassword(t *testing.T) {
	if !strings.Contains(usage, "set-password") {
		t.Fatalf("usage doesn't list set-password:\n%s", usage)
	}
}
