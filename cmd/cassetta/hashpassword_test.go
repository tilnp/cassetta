package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// fakeInput is standard input: a pipe (reader) or a terminal that returns entries one per ReadPassword.
type fakeInput struct {
	io.Reader
	terminal bool
	entries  []string
	err      error
}

func (f *fakeInput) IsTerminal() bool { return f.terminal }

func (f *fakeInput) ReadPassword() ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	if len(f.entries) == 0 {
		return nil, io.EOF
	}
	e := f.entries[0]
	f.entries = f.entries[1:]
	return []byte(e), nil
}

func pipe(s string) *fakeInput { return &fakeInput{Reader: strings.NewReader(s)} }

func runHashPassword(t *testing.T, in passwordInput, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = hashPassword(args, in, &out, &errOut)
	return code, out.String(), errOut.String()
}

// assertHashOf checks that stdout is one PHC line with the default parameters whose hash verifies pw.
func assertHashOf(t *testing.T, stdout, pw string) {
	t.Helper()
	line, ok := strings.CutSuffix(stdout, "\n")
	if !ok || strings.Contains(line, "\n") {
		t.Fatalf("stdout = %q, want one line", stdout)
	}
	h, err := password.Parse(line)
	if err != nil {
		t.Fatalf("stdout %q: %v", stdout, err)
	}
	if h.Params() != password.Default {
		t.Fatalf("params %+v, want the default %+v", h.Params(), password.Default)
	}
	if !h.Verify(pw) {
		t.Fatalf("the printed hash doesn't verify the password")
	}
}

func TestHashPasswordFromAPipe(t *testing.T) {
	const pw = "correct horse battery staple"
	for name, input := range map[string]string{
		"newline":       pw + "\n",
		"crlf":          pw + "\r\n",
		"no newline":    pw,
		"a second line": pw + "\nignored\n",
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := runHashPassword(t, pipe(input))
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			assertHashOf(t, out, pw)
			if strings.Contains(errOut, pw) {
				t.Fatalf("stderr shows the password: %q", errOut)
			}
		})
	}
}

func TestHashPasswordFromATerminal(t *testing.T) {
	const pw = "a terminal password, twice"
	code, out, errOut := runHashPassword(t, &fakeInput{terminal: true, entries: []string{pw, pw}})
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	assertHashOf(t, out, pw)
	if !strings.Contains(errOut, "Password: ") || !strings.Contains(errOut, "Repeat: ") {
		t.Fatalf("stderr = %q, want both prompts", errOut)
	}
	if strings.Contains(errOut, pw) {
		t.Fatalf("stderr shows the password: %q", errOut)
	}
}

// Characters, not bytes: 15 two-byte letters are enough, 1,024 four-byte ones are not too many.
func TestHashPasswordLengthInCharacters(t *testing.T) {
	for name, pw := range map[string]string{
		"15 characters":   strings.Repeat("ž", 15),
		"1024 characters": strings.Repeat("🎵", 1024),
		"spaces count":    "  fifteen chars ",
		"a tab":           "fifteen\tchars!!",
		// NFC first (ADR-0015): 30 code points typed, 15 characters once composed.
		"15 characters typed decomposed": strings.Repeat("c\u030c", 15),
		// 2,048 code points typed, 1,024 composed; 1,024 Hangul syllables typed as 3,072 jamo (9,216 bytes).
		"1024 characters typed decomposed":    strings.Repeat("c\u030c", 1024),
		"1024 Hangul syllables typed as jamo": strings.Repeat("\u1100\u1161\u11a8", 1024),
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := runHashPassword(t, pipe(pw+"\n"))
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			assertHashOf(t, out, pw)
		})
	}
}

func TestHashPasswordRefuses(t *testing.T) {
	const secret = "secretpw"
	// Hangul syllables typed as jamo, 9 bytes each: a line just over password.MaxBytes, refused before it is checked.
	overMaxBytes := secret + strings.Repeat("\u1100\u1161\u11a8", password.MaxBytes/9)
	if len(overMaxBytes) <= password.MaxBytes+2 {
		t.Fatalf("%d bytes: not over the line bound", len(overMaxBytes))
	}
	cases := map[string]*fakeInput{
		"empty":                   pipe(""),
		"empty line":              pipe("\n"),
		"14 characters":           pipe(secret + "123456\n"),
		"1025 characters":         pipe(secret + strings.Repeat("x", 1017) + "\n"),
		"a huge line":             pipe(secret + strings.Repeat("x", 1<<20)),
		"invalid UTF-8":           pipe(secret + "\xff\xfe long enough\n"),
		"an unassigned character": pipe(secret + "\u0378 long enough\n"),
		// 28 code points typed, 14 characters once composed.
		"14 characters typed decomposed": pipe(secret + strings.Repeat("c\u030c", 6) + "\n"),
		// U+0958 is excluded from composition: NFC makes 1,000 of them 2,000 characters.
		"2000 characters once normalized": pipe(secret + strings.Repeat("\u0958", 1000) + "\n"),
		"over MaxBytes":                   pipe(overMaxBytes + "\n"),
		"terminal mismatch":               {terminal: true, entries: []string{secret + " one entry", secret + " another one"}},
		"terminal too short":              {terminal: true, entries: []string{secret, secret}},
		"terminal read fails":             {terminal: true, err: errors.New("read failed")},
		"terminal ends early":             {terminal: true, entries: []string{secret + " only once!!"}},
		"pipe read fails":                 {Reader: io.MultiReader(strings.NewReader(secret), errReader{})},
		"terminal empty entries":          {terminal: true, entries: []string{"", ""}},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := runHashPassword(t, in)
			if code != 1 {
				t.Fatalf("exit %d, want 1 (stdout %q, stderr %q)", code, out, errOut)
			}
			if out != "" {
				t.Fatalf("stdout = %q, want nothing", out)
			}
			if errOut == "" || strings.Contains(errOut, secret) {
				t.Fatalf("stderr = %q, want a reason without the password", errOut)
			}
		})
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestHashPasswordTakesNoArguments(t *testing.T) {
	code, out, errOut := runHashPassword(t, pipe("a password on the command line\n"), "hunter2hunter2hunter2")
	if code != 2 || out != "" || !strings.Contains(errOut, "usage") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 2 with usage", code, out, errOut)
	}
	if strings.Contains(errOut, "hunter2") {
		t.Fatalf("stderr echoes the argument: %q", errOut)
	}
}

func TestUsageListsHashPassword(t *testing.T) {
	if !strings.Contains(usage, "hash-password") {
		t.Fatalf("usage doesn't list hash-password:\n%s", usage)
	}
}

// A hash of a password typed decomposed verifies it composed, and the other way round (NFC, ADR-0015).
func TestHashPasswordNormalizes(t *testing.T) {
	const composed, decomposed = "klju\u010d za \u010dasovnik", "kljuc\u030c za c\u030casovnik"
	for typed, other := range map[string]string{composed: decomposed, decomposed: composed} {
		code, out, errOut := runHashPassword(t, pipe(typed+"\n"))
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		assertHashOf(t, out, other)
	}
}

// A refused character gets a fixed message that names no character of the password.
func TestHashPasswordNamesAnUnassignedCharacter(t *testing.T) {
	code, _, errOut := runHashPassword(t, pipe("long enough secret \u0378\n"))
	want := "cassetta hash-password: the password has a character Unicode " + password.UnicodeVersion + " does not assign\n"
	if code != 1 || errOut != want {
		t.Fatalf("exit %d, stderr %q; want 1, %q", code, errOut, want)
	}
}

// More than 30 combining marks in a row can't be put in NFC by x/text (ADR-0015): a fixed message, exit 1.
func TestHashPasswordRefusesALongRunOfMarks(t *testing.T) {
	code, out, errOut := runHashPassword(t, pipe("long enough secret a"+strings.Repeat("\u0301", 31)+"\n"))
	want := "cassetta hash-password: the password has more than 30 combining marks in a row\n"
	if code != 1 || out != "" || errOut != want {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, errOut, want)
	}
}
