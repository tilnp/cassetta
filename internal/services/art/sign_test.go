package art

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

const (
	mbidA = "aaaaaaaa-0000-4000-8000-00000000000a"
	mbidB = "bbbbbbbb-0000-4000-8000-00000000000b"
)

// The signature is the same for the same cover, and another one for any other kind, id, cover or key.
func TestSign(t *testing.T) {
	key, otherKey := bytes.Repeat([]byte{1}, keySize), bytes.Repeat([]byte{2}, keySize)
	s := signer{key: key}
	sig := s.sign(persistence.KindRelease, 7, mbidA)
	if len(sig) != 43 || sig != s.sign(persistence.KindRelease, 7, mbidA) {
		t.Fatalf("signature %q, then %q; want 43 characters, twice the same", sig, s.sign(persistence.KindRelease, 7, mbidA))
	}
	if !s.verify(sig, persistence.KindRelease, 7, mbidA) {
		t.Error("its own signature doesn't verify")
	}
	for name, ok := range map[string]bool{
		"another kind":  s.verify(sig, persistence.KindTrack, 7, mbidA),
		"another id":    s.verify(sig, persistence.KindRelease, 8, mbidA),
		"a negative id": s.verify(sig, persistence.KindRelease, -7, mbidA),
		"another cover": s.verify(sig, persistence.KindRelease, 7, mbidB),
		"no cover":      s.verify(sig, persistence.KindRelease, 7, ""),
		"another key":   signer{key: otherKey}.verify(sig, persistence.KindRelease, 7, mbidA),
	} {
		if ok {
			t.Errorf("%s: the signature still verifies", name)
		}
	}
}

// Only the exact text is accepted: not a shorter or longer one, nor another base64 spelling of the same bytes.
func TestVerifyRefusesOtherSpellings(t *testing.T) {
	s := signer{key: bytes.Repeat([]byte{1}, keySize)}
	sig := s.sign(persistence.KindTrack, 1, mbidA)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	for _, bad := range []string{"", sig[:42], sig + "=", sig + "A", " " + sig, sig + "\n"} {
		if s.verify(bad, persistence.KindTrack, 1, mbidA) {
			t.Errorf("%q verifies, the signature is %q", bad, sig)
		}
	}
	for _, c := range alphabet { // the last character carries two bits that decode to nothing
		if bad := sig[:42] + string(c); bad != sig && s.verify(bad, persistence.KindTrack, 1, mbidA) {
			t.Errorf("%q verifies, the signature is %q", bad, sig)
		}
	}
}

// The signed fields can't run into each other: no two different covers have the same signed bytes.
func TestSignedMessageIsUnambiguous(t *testing.T) {
	seen := map[string]string{}
	for _, kind := range []persistence.Kind{persistence.KindRelease, persistence.KindTrack, persistence.KindArtist, "release1", ""} {
		for _, id := range []int64{0, 1, 11, 256, '1', math.MaxInt64, math.MinInt64} {
			for _, mbid := range []string{"", "1", "11", mbidA, "\x00", "\x00" + mbidA} {
				m := string(message(kind, id, mbid))
				what := string(kind) + "|" + string(message("", id, "")) + "|" + mbid
				if other, ok := seen[m]; ok && other != what {
					t.Errorf("%q and %q are signed as the same bytes", what, other)
				}
				seen[m] = what
			}
		}
	}
	if len(seen) != 5*7*6 {
		t.Errorf("%d different messages, want %d", len(seen), 5*7*6)
	}
}

// A new key counts at once: the service reads it for every answer.
func TestANewKeyWorksWithoutARestart(t *testing.T) {
	f := newFixture(t)
	f.ensureKey()
	before, err := f.svc.signer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	old := before.sign(persistence.KindArtist, 3, mbidA)
	if err := f.svc.RotateKey(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := f.svc.signer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after.verify(old, persistence.KindArtist, 3, mbidA) {
		t.Error("an address signed with the old key still verifies")
	}
	if !after.verify(after.sign(persistence.KindArtist, 3, mbidA), persistence.KindArtist, 3, mbidA) {
		t.Error("the new key's own signature doesn't verify")
	}
}

func TestSignerNeedsAKey(t *testing.T) {
	if _, err := newFixture(t).svc.signer(t.Context()); err == nil {
		t.Fatal("a signer without a key")
	}
}

// An answer's addresses: signed for exactly this entity and cover, the same every time, none without a cover, and the MBID in
// none of them.
func TestAddresses(t *testing.T) {
	f := newCoverFixture(t)
	a, err := f.svc.Addresses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := a.Of(KindTrack, 7, mbidA)
	sig := f.svcSign(KindTrack, 7, mbidA)
	want := Address{Small: "/api/art/track/7?sig=" + sig + "&size=small", Large: "/api/art/track/7?sig=" + sig + "&size=large"}
	if got == nil || *got != want {
		t.Fatalf("%+v, want %+v", got, want)
	}
	for _, none := range []string{"", "../../etc/passwd", "AAAAAAAA-0000-4000-8000-00000000000A"} {
		if got := a.Of(KindTrack, 7, none); got != nil {
			t.Errorf("a cover %q has the address %+v", none, got)
		}
	}
	if err := f.store.SetSetting(t.Context(), persistence.SettingCoverArt, json.RawMessage(`false`)); err != nil {
		t.Fatal(err)
	}
	if a, err = f.svc.Addresses(t.Context()); err != nil || a.Of(KindTrack, 7, mbidA) != nil {
		t.Errorf("switched off: %+v, %v; want no address", a.Of(KindTrack, 7, mbidA), err)
	}
	f.exec(`DELETE FROM settings WHERE key = 'cover_art'`)
	if _, err := f.svc.Addresses(t.Context()); err == nil || errors.Is(err, errs.ErrNotFound) {
		t.Errorf("without the setting: %v, want an internal error", err)
	}
}

func (f *fixture) svcSign(kind Kind, id int64, mbid string) string {
	f.t.Helper()
	s, err := f.svc.signer(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return s.sign(kind, id, mbid)
}
