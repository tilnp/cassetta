package password_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/password"
)

// cheap are the cheapest parameters Parse accepts, so tests don't spend 64 MiB and three passes per hash.
var cheap = password.Params{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32}

func mustHash(t *testing.T, pw string, p password.Params) password.Hash {
	t.Helper()
	h, err := password.NewWithParams(pw, p)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHashVerifiesItsPasswordOnly(t *testing.T) {
	h := mustHash(t, "correct horse battery staple", cheap)
	if !h.Verify("correct horse battery staple") {
		t.Fatal("the hash refuses its own password")
	}
	for _, wrong := range []string{"", "correct horse battery stapl", "correct horse battery staple ", "Correct horse battery staple"} {
		if h.Verify(wrong) {
			t.Errorf("the hash accepts %q", wrong)
		}
	}
}

// The ADR-0015 amendment: argon2id v19, 64 MiB, 3 passes, 4 lanes, a 16-byte salt and a 32-byte key.
func TestDefaultParametersAreTheADRs(t *testing.T) {
	want := password.Params{MemoryKiB: 65536, Passes: 3, Lanes: 4, SaltLen: 16, KeyLen: 32}
	if password.Default != want {
		t.Fatalf("Default = %+v, want %+v", password.Default, want)
	}
	h, err := password.New("a password of fifteen+")
	if err != nil {
		t.Fatal(err)
	}
	phc := h.Encode()
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=4" {
		t.Fatalf("PHC string %q, want $argon2id$v=19$m=65536,t=3,p=4$<salt>$<key>", phc)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		t.Fatalf("salt %q: %d bytes, err %v; want 16 bytes of unpadded base64", parts[4], len(salt), err)
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != 32 {
		t.Fatalf("key %q: %d bytes, err %v; want 32 bytes of unpadded base64", parts[5], len(key), err)
	}
	if h.Params() != want {
		t.Fatalf("Params() = %+v, want %+v", h.Params(), want)
	}
	if !h.Verify("a password of fifteen+") {
		t.Fatal("a default hash refuses its password")
	}
}

func TestTwoHashesOfOnePasswordDiffer(t *testing.T) {
	a, b := mustHash(t, "same password", cheap), mustHash(t, "same password", cheap)
	if a.Encode() == b.Encode() {
		t.Fatal("two hashes of one password are equal: the salt isn't random")
	}
}

func TestParseRoundTrips(t *testing.T) {
	h := mustHash(t, "round trip", cheap)
	p, err := password.Parse(h.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if p.Encode() != h.Encode() || p.Params() != cheap || !p.Verify("round trip") {
		t.Fatalf("parsed %q, params %+v", p.Encode(), p.Params())
	}
}

// A hash from another tool with other parameters inside the bounds verifies with its own parameters. The reference
// value comes from an independent implementation (OpenSSL's, through Node 24): crypto.argon2Sync('argon2id',
// {message: 'hunter2hunter2', nonce: 'somesaltsomesalt', parallelism: 2, tagLength: 24, memory: 32768, passes: 2}).
func TestParseAcceptsOtherParametersWithinBounds(t *testing.T) {
	const ref = "$argon2id$v=19$m=32768,t=2,p=2$c29tZXNhbHRzb21lc2FsdA$GFiurCo3WgcII1tl3yi2R0RB0seXgODr"
	h, err := password.Parse(ref)
	if err != nil {
		t.Fatalf("Parse(reference) = %v", err)
	}
	if got := h.Params(); got != (password.Params{MemoryKiB: 32768, Passes: 2, Lanes: 2, SaltLen: 16, KeyLen: 24}) {
		t.Fatalf("Params() = %+v", got)
	}
	if !h.Verify("hunter2hunter2") || h.Verify("hunter2hunter3") {
		t.Fatal("the reference hash doesn't verify its password, or verifies another")
	}
}

func TestParseRefusesMalformedHashes(t *testing.T) {
	valid := mustHash(t, "x", cheap).Encode()
	parts := strings.Split(valid, "$") // "", argon2id, v=19, m=…,t=…,p=…, salt, key
	with := func(i int, v string) string {
		p := append([]string(nil), parts...)
		p[i] = v
		return strings.Join(p, "$")
	}
	b64 := func(n int) string { return base64.RawStdEncoding.EncodeToString(make([]byte, n)) }
	cases := map[string]string{
		"empty":                 "",
		"garbage":               "secretgarbage",
		"argon2i":               with(1, "argon2i"),
		"argon2d":               with(1, "argon2d"),
		"bcrypt":                "$2b$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW",
		"version 16":            with(2, "v=16"),
		"no version":            strings.Join(append(parts[:2:2], parts[3:]...), "$"),
		"memory too low":        with(3, "m=19455,t=1,p=1"),
		"memory too high":       with(3, "m=1048577,t=1,p=1"),
		"no passes":             with(3, "m=19456,t=0,p=1"),
		"too many passes":       with(3, "m=19456,t=11,p=1"),
		"no lanes":              with(3, "m=19456,t=1,p=0"),
		"too many lanes":        with(3, "m=19456,t=1,p=17"),
		"parameter order":       with(3, "t=1,m=19456,p=1"),
		"extra parameter":       with(3, "m=19456,t=1,p=1,keyid=x"),
		"leading zero":          with(3, "m=019456,t=1,p=1"),
		"sign":                  with(3, "m=+19456,t=1,p=1"),
		"not a number":          with(3, "m=lots,t=1,p=1"),
		"overflow":              with(3, "m=99999999999999999999,t=1,p=1"),
		"short salt":            with(4, b64(15)),
		"long salt":             with(4, b64(65)),
		"short key":             with(5, b64(15)),
		"long key":              with(5, b64(65)),
		"padded base64":         with(5, base64.StdEncoding.EncodeToString(make([]byte, 32))),
		"url base64":            with(4, strings.Repeat("_", 22)),
		"non-canonical base64":  with(4, b64(16)[:21]+"B"),
		"missing key":           strings.Join(parts[:5], "$"),
		"trailing field":        valid + "$x",
		"trailing newline":      valid + "\n",
		"leading space":         " " + valid,
		"no leading dollar":     strings.TrimPrefix(valid, "$"),
		"invalid utf-8 garbage": "$argon2id$v=19$\xff",
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			h, err := password.Parse(s)
			if err == nil {
				t.Fatalf("Parse accepted %q", s)
			}
			var pe *password.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %T %v, want *password.ParseError", err, err)
			}
			if s != "" && strings.Contains(err.Error(), s) || strings.Contains(err.Error(), "secret") {
				t.Fatalf("the error quotes the input: %v", err)
			}
			if h.Verify("x") || h.Verify("") {
				t.Fatal("the zero Hash a failed Parse returns verifies a password")
			}
		})
	}
}

func TestNewWithParamsRefusesParametersOutOfBounds(t *testing.T) {
	for _, p := range []password.Params{
		{MemoryKiB: password.MinMemoryKiB - 1, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 32},
		{MemoryKiB: password.MinMemoryKiB, Passes: 0, Lanes: 1, SaltLen: 16, KeyLen: 32},
		{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 0, SaltLen: 16, KeyLen: 32},
		{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 8, KeyLen: 32},
		{MemoryKiB: password.MinMemoryKiB, Passes: 1, Lanes: 1, SaltLen: 16, KeyLen: 8},
	} {
		if _, err := password.NewWithParams("x", p); err == nil {
			t.Errorf("NewWithParams(%+v) accepted parameters out of bounds", p)
		}
	}
}

// ADR-0020: no hash in a log line. Formatting or logging a Hash never shows its PHC string, salt or key.
func TestHashNeverPrintsItself(t *testing.T) {
	h := mustHash(t, "x", cheap)
	phc := h.Encode()
	parts := strings.Split(phc, "$")
	var logged strings.Builder
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("config", "hash", h)
	for _, out := range []string{
		fmt.Sprint(h), fmt.Sprintf("%v %+v %#v %s %q", h, h, h, h, h), logged.String(),
	} {
		for _, secret := range []string{phc, parts[4], parts[5]} {
			if strings.Contains(out, secret) {
				t.Fatalf("%q shows the hash", out)
			}
		}
	}
}
