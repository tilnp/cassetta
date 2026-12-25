package art

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"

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
