package art

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"net/url"
	"strconv"

	"github.com/tilnp/cassetta/internal/domain/mbid"
	"github.com/tilnp/cassetta/internal/persistence"
)

// signer signs covers' addresses with the key as it is now (ADR-0022). Take a new one for every answer.
type signer struct{ key []byte }

func (s *Service) signer(ctx context.Context) (signer, error) {
	k, err := s.key(ctx)
	return signer{key: k}, err
}

// Signed is the part of a cover's address that Cassetta makes. Cover stands for the cover: made from its release's MBID with
// the key, since the MBID itself is never sent (ADR-0012). Sig signs the kind, the id and Cover, so an address can be
// verified by itself, before anything about the entity is read.
type Signed struct{ Cover, Sig string }

// What a MAC is for: one made for the one is never valid for the other.
const (
	forCover   = "cassetta cover"
	forAddress = "cassetta address"
)

// address is always the same for an entity's cover, so a browser can keep the cover, and another one once the cover changes.
// It says that Cassetta gave the address out, not that the caller may see the entity.
func (s signer) address(kind persistence.Kind, id int64, mbid string) Signed {
	cover := s.mac(forCover, kind, id, mbid)
	return Signed{Cover: cover, Sig: s.mac(forAddress, kind, id, cover)}
}

// verify says whether Cassetta gave this address out, with the key as it is now.
func (s signer) verify(a Signed, kind persistence.Kind, id int64) bool {
	return equal(a.Sig, s.mac(forAddress, kind, id, a.Cover))
}

// names says whether an address that verify accepted is that of the entity's cover with this MBID.
func (s signer) names(a Signed, kind persistence.Kind, id int64, mbid string) bool {
	return equal(a.Cover, s.mac(forCover, kind, id, mbid))
}

// equal compares in constant time, and the text rather than the bytes, which have several base64 spellings.
func equal(a, b string) bool { return hmac.Equal([]byte(a), []byte(b)) }

func (s signer) mac(purpose string, kind persistence.Kind, id int64, value string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(message(purpose, kind, id, value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// message is what a MAC is over: what it is for, the kind, the id in 8 bytes and the value. Purposes and kinds have no zero
// byte and the id has a fixed length, so two different ones never give the same bytes.
func message(purpose string, kind persistence.Kind, id int64, value string) []byte {
	m := append([]byte(purpose+"\x00"), kind...)
	m = append(m, 0)
	m = binary.BigEndian.AppendUint64(m, uint64(id)) //nolint:gosec // the same 64 bits
	return append(m, value...)
}

// Address is where a cover is served, a small and a large one.
type Address struct{ Small, Large string }

// Addresses makes the addresses of one answer's covers. The zero value makes none.
type Addresses struct{ signer *signer }

// Addresses reads what the addresses need as it is now: whether covers are shown, and the key. Take a new one for every
// answer.
func (s *Service) Addresses(ctx context.Context) (Addresses, error) {
	if on, err := s.enabled(ctx); err != nil || !on {
		return Addresses{}, err
	}
	sg, err := s.signer(ctx)
	if err != nil {
		return Addresses{}, err
	}
	return Addresses{signer: &sg}, nil
}

// Of is the address of an entity's cover; nil without a cover, or while covers are switched off. The MBID isn't in it.
func (a Addresses) Of(kind Kind, id int64, coverMBID string) *Address {
	if a.signer == nil || !mbid.Valid(coverMBID) {
		return nil
	}
	signed := a.signer.address(kind, id, coverMBID)
	at := func(size string) string {
		q := url.Values{"size": {size}, "cover": {signed.Cover}, "sig": {signed.Sig}}
		return "/api/art/" + url.PathEscape(string(kind)) + "/" + strconv.FormatInt(id, 10) + "?" + q.Encode()
	}
	return &Address{Small: at("small"), Large: at("large")}
}
