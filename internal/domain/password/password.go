// Package password hashes and verifies the admin password with argon2id (ADR-0015 and its M4 amendment). A hash is a
// PHC string: $argon2id$v=19$m=<KiB>,t=<passes>,p=<lanes>$<salt>$<key>, salt and key in unpadded standard base64.
package password

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are argon2id's cost parameters and the salt and key sizes.
type Params struct {
	MemoryKiB uint32 // m
	Passes    uint32 // t
	Lanes     uint8  // p
	SaltLen   int    // bytes
	KeyLen    int    // bytes
}

// Default are the parameters of a new hash: RFC 9106's second recommended option (ADR-0015 amendment).
var Default = Params{MemoryKiB: 64 * 1024, Passes: 3, Lanes: 4, SaltLen: 16, KeyLen: 32}

// Bounds of the parameters a hash may have. The minimum memory is OWASP's minimum for argon2id; the maxima keep one
// verification's memory and time bounded.
const (
	MinMemoryKiB = 19 * 1024
	MaxMemoryKiB = 1024 * 1024
	MinPasses    = 1
	MaxPasses    = 10
	MinLanes     = 1
	MaxLanes     = 16
	MinSaltLen   = 16
	MaxSaltLen   = 64
	MinKeyLen    = 16
	MaxKeyLen    = 64
)

// version is argon2's version 1.3 (0x13), the only one accepted.
const version = 19

var b64 = base64.RawStdEncoding.Strict()

// alphabet is standard base64's.
const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// ParseError says why a string is not an acceptable hash. Its reason is fixed text: it never quotes the input.
type ParseError struct {
	Reason string
}

func (e *ParseError) Error() string { return "password hash: " + e.Reason }

func parseErr(reason string) error { return &ParseError{Reason: reason} }

// Hash is an argon2id hash. Its zero value verifies no password. It never formats or logs itself (ADR-0020); Encode
// returns the PHC string.
type Hash struct {
	params    Params
	salt, key []byte
}

// New hashes password's normalized form (Normalize) with the Default parameters and a random salt.
func New(password string) (Hash, error) { return NewWithParams(password, Default) }

// NewWithParams hashes password's normalized form (Normalize) with p and a random salt; p must be within the bounds.
func NewWithParams(password string, p Params) (Hash, error) {
	if err := p.check(); err != nil {
		return Hash{}, err
	}
	normalized, err := Normalize(password)
	if err != nil {
		return Hash{}, err
	}
	salt := make([]byte, p.SaltLen)
	_, _ = rand.Read(salt) // crypto/rand.Read never returns an error
	return Hash{params: p, salt: salt, key: derive(normalized, salt, p)}, nil
}

func derive(password string, salt []byte, p Params) []byte {
	return argon2.IDKey([]byte(password), salt, p.Passes, p.MemoryKiB, p.Lanes, uint32(p.KeyLen)) //nolint:gosec // KeyLen ≤ MaxKeyLen
}

func (p Params) check() error {
	switch {
	case p.MemoryKiB < MinMemoryKiB:
		return parseErr("memory below 19 MiB")
	case p.MemoryKiB > MaxMemoryKiB:
		return parseErr("memory above 1 GiB")
	case p.Passes < MinPasses || p.Passes > MaxPasses:
		return parseErr("passes outside 1 to 10")
	case p.Lanes < MinLanes || p.Lanes > MaxLanes:
		return parseErr("lanes outside 1 to 16")
	case p.SaltLen < MinSaltLen || p.SaltLen > MaxSaltLen:
		return parseErr("salt outside 16 to 64 bytes")
	case p.KeyLen < MinKeyLen || p.KeyLen > MaxKeyLen:
		return parseErr("key outside 16 to 64 bytes")
	}
	return nil
}

// Parse reads a PHC string. It accepts only argon2id version 19 with the parameters in the order m, t, p, canonical
// unpadded base64, and parameters, salt and key within the bounds.
func Parse(s string) (Hash, error) {
	fields := strings.Split(s, "$")
	if len(fields) != 6 || fields[0] != "" {
		return Hash{}, parseErr("not a PHC string ($argon2id$v=19$m=…,t=…,p=…$salt$key)")
	}
	if fields[1] != "argon2id" {
		return Hash{}, parseErr("not argon2id")
	}
	if fields[2] != "v="+strconv.Itoa(version) {
		return Hash{}, parseErr("not version 19")
	}
	p, err := parseParams(fields[3])
	if err != nil {
		return Hash{}, err
	}
	salt, ok := decodeB64(fields[4])
	if !ok {
		return Hash{}, parseErr("the salt is not unpadded standard base64")
	}
	key, ok := decodeB64(fields[5])
	if !ok {
		return Hash{}, parseErr("the key is not unpadded standard base64")
	}
	p.SaltLen, p.KeyLen = len(salt), len(key)
	if err := p.check(); err != nil {
		return Hash{}, err
	}
	return Hash{params: p, salt: salt, key: key}, nil
}

// parseParams reads "m=<n>,t=<n>,p=<n>" in this order, each a decimal without sign or leading zero.
func parseParams(s string) (Params, error) {
	names := []string{"m", "t", "p"}
	parts := strings.Split(s, ",")
	if len(parts) != len(names) {
		return Params{}, parseErr("parameters are not m, t and p")
	}
	var v [3]uint32
	for i, part := range parts {
		value, ok := strings.CutPrefix(part, names[i]+"=")
		if !ok {
			return Params{}, parseErr("parameters are not m, t and p in this order")
		}
		n, ok := decimal(value)
		if !ok {
			return Params{}, parseErr("a parameter is not a decimal number")
		}
		v[i] = n
	}
	if v[2] > MaxLanes {
		return Params{}, parseErr("lanes outside 1 to 16")
	}
	return Params{MemoryKiB: v[0], Passes: v[1], Lanes: uint8(v[2])}, nil //nolint:gosec // v[2] ≤ MaxLanes, checked above
}

// decimal parses a uint32 written without sign or leading zero ("0" itself is allowed).
func decimal(s string) (uint32, bool) {
	if s == "" || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 32)
	return uint32(n), err == nil
}

// decodeB64 decodes canonical unpadded standard base64. The decoder alone skips '\r' and '\n', so the alphabet is
// checked first.
func decodeB64(s string) ([]byte, bool) {
	if strings.ContainsFunc(s, func(c rune) bool { return !strings.ContainsRune(alphabet, c) }) {
		return nil, false
	}
	b, err := b64.DecodeString(s)
	return b, err == nil
}

// Params are the hash's parameters.
func (h Hash) Params() Params { return h.params }

// Encode returns the PHC string.
func (h Hash) Encode() string {
	p := h.params
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		version, p.MemoryKiB, p.Passes, p.Lanes, b64.EncodeToString(h.salt), b64.EncodeToString(h.key))
}

// Fingerprint is the SHA-256 of the PHC string, in hex: which hash it is, to compare with another. It can't be used to sign in or to
// test password guesses, since the salt and the key can't be recovered from it.
func (h Hash) Fingerprint() string {
	sum := sha256.Sum256([]byte(h.Encode()))
	return hex.EncodeToString(sum[:])
}

// Verify reports whether password is the hashed one. It derives the key of password's normalized form (Normalize)
// with the hash's own parameters and compares in constant time. The zero Hash (a failed Parse) verifies nothing, and
// neither does a password Normalize refuses.
func (h Hash) Verify(password string) bool {
	if len(h.key) == 0 || h.params.check() != nil {
		return false
	}
	normalized, err := Normalize(password)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derive(normalized, h.salt, h.params), h.key) == 1
}

// redacted is what a Hash shows when formatted or logged.
const redacted = "argon2id(redacted)"

// String hides the hash: it is not for logs (ADR-0020).
func (h Hash) String() string { return redacted }

// GoString hides the hash from %#v.
func (h Hash) GoString() string { return redacted }

// Format hides the hash from every verb, %+v and %q included.
func (h Hash) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// LogValue hides the hash from slog.
func (h Hash) LogValue() slog.Value { return slog.StringValue(redacted) }
