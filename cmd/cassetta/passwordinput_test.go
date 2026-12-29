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

// ask runs askPassword and returns what it wrote, too.
func ask(in passwordInput) (pw, stderr string, err error) {
	var errOut bytes.Buffer
	pw, err = askPassword(in, &errOut)
	return pw, errOut.String(), err
}

func TestAskPasswordFromAPipe(t *testing.T) {
	const pw = "correct horse battery staple"
	for name, input := range map[string]string{
		"newline":       pw + "\n",
		"crlf":          pw + "\r\n",
		"no newline":    pw,
		"a second line": pw + "\nignored\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got, errOut, err := ask(pipe(input)); err != nil || got != pw || errOut != "" {
				t.Fatalf("%q, %v, stderr %q; want the password and nothing else", got, err, errOut)
			}
		})
	}
}

func TestAskPasswordFromATerminal(t *testing.T) {
	const pw = "a terminal password, twice"
	got, errOut, err := ask(&fakeInput{terminal: true, entries: []string{pw, pw}})
	if err != nil || got != pw {
		t.Fatalf("%q, %v; want the password", got, err)
	}
	if errOut != "Password: \nRepeat: \n" {
		t.Fatalf("stderr = %q, want both prompts and nothing else", errOut)
	}
}

// Characters, not bytes: 15 two-byte letters are enough, 1,024 four-byte ones are not too many.
func TestAskPasswordLengthInCharacters(t *testing.T) {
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
			if got, _, err := ask(pipe(pw + "\n")); err != nil || got != pw {
				t.Fatalf("%d bytes, %v; want the password as it was typed", len(got), err)
			}
		})
	}
}

func TestAskPasswordRefuses(t *testing.T) {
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
			got, errOut, err := ask(in)
			if err == nil || got != "" {
				t.Fatalf("%q, %v; want nothing and a reason", got, err)
			}
			if strings.Contains(err.Error()+errOut, secret) {
				t.Fatalf("%v, stderr %q: shows the password", err, errOut)
			}
		})
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }

// A refused character gets a fixed message that names no character of the password.
func TestAskPasswordNamesAnUnassignedCharacter(t *testing.T) {
	_, _, err := ask(pipe("long enough secret \u0378\n"))
	want := "the password has a character Unicode " + password.UnicodeVersion + " does not assign"
	if err == nil || err.Error() != want {
		t.Fatalf("%v; want %q", err, want)
	}
}

// More than 30 combining marks in a row can't be put in NFC by x/text (ADR-0015): a fixed message.
func TestAskPasswordRefusesALongRunOfMarks(t *testing.T) {
	_, _, err := ask(pipe("long enough secret a" + strings.Repeat("\u0301", 31) + "\n"))
	const want = "the password has more than 30 combining marks in a row"
	if err == nil || err.Error() != want {
		t.Fatalf("%v; want %q", err, want)
	}
}
