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

// sign is the signature of an entity's cover: always the same one, so a browser can keep the cover, and another one once
// the cover changes. It says that Cassetta gave the address out, not that the caller may see the entity.
func (s signer) sign(kind persistence.Kind, id int64, mbid string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(message(kind, id, mbid))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// verify compares in constant time, and the text rather than the bytes, which have several base64 spellings.
func (s signer) verify(sig string, kind persistence.Kind, id int64, mbid string) bool {
	return hmac.Equal([]byte(sig), []byte(s.sign(kind, id, mbid)))
}

// message is what is signed: what the signature is for, the kind, the id in 8 bytes and the MBID. A kind has no zero
// byte and the id a fixed length, so two different covers never give the same bytes.
func message(kind persistence.Kind, id int64, mbid string) []byte {
	m := append([]byte("cassetta cover\x00"), kind...)
	m = append(m, 0)
	m = binary.BigEndian.AppendUint64(m, uint64(id)) //nolint:gosec // the same 64 bits
	return append(m, mbid...)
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

// Of is the address of an entity's cover; nil without a cover, or while covers are switched off. The MBID is signed, not shown.
func (a Addresses) Of(kind Kind, id int64, coverMBID string) *Address {
	if a.signer == nil || !mbid.Valid(coverMBID) {
		return nil
	}
	sig := a.signer.sign(kind, id, coverMBID)
	at := func(size string) string {
		q := url.Values{"size": {size}, "sig": {sig}}
		return "/api/art/" + url.PathEscape(string(kind)) + "/" + strconv.FormatInt(id, 10) + "?" + q.Encode()
	}
	return &Address{Small: at("small"), Large: at("large")}
}
