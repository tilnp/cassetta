package art

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

const (
	mbidA = "aaaaaaaa-0000-4000-8000-00000000000a"
	mbidB = "bbbbbbbb-0000-4000-8000-00000000000b"
)

// An address is the same for the same cover, and another one for any other kind, id, cover or key.
func TestSign(t *testing.T) {
	key, otherKey := bytes.Repeat([]byte{1}, keySize), bytes.Repeat([]byte{2}, keySize)
	s := signer{key: key}
	a := s.address(persistence.KindRelease, 7, mbidA)
	if len(a.Cover) != 43 || len(a.Sig) != 43 || a.Cover == a.Sig || a != s.address(persistence.KindRelease, 7, mbidA) {
		t.Fatalf("%+v, then %+v; want 43 characters each, twice the same", a, s.address(persistence.KindRelease, 7, mbidA))
	}
	if !s.verify(a, persistence.KindRelease, 7) || !s.names(a, persistence.KindRelease, 7, mbidA) {
		t.Error("its own address doesn't verify")
	}
	for name, ok := range map[string]bool{
		"another kind":             s.verify(a, persistence.KindTrack, 7),
		"another id":               s.verify(a, persistence.KindRelease, 8),
		"a negative id":            s.verify(a, persistence.KindRelease, -7),
		"another key":              signer{key: otherKey}.verify(a, persistence.KindRelease, 7),
		"the cover as a signature": s.verify(Signed{Cover: mbidA, Sig: a.Cover}, persistence.KindRelease, 7),
		"names another cover":      s.names(a, persistence.KindRelease, 7, mbidB),
		"names no cover":           s.names(a, persistence.KindRelease, 7, ""),
		"names another kind's":     s.names(a, persistence.KindTrack, 7, mbidA),
		"names another id's":       s.names(a, persistence.KindRelease, 8, mbidA),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Only the exact text is accepted: not a shorter or longer one, nor another base64 spelling of the same bytes.
func TestVerifyRefusesOtherSpellings(t *testing.T) {
	s := signer{key: bytes.Repeat([]byte{1}, keySize)}
	a := s.address(persistence.KindTrack, 1, mbidA)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	spellings := func(v string) []string {
		out := []string{"", v[:42], v + "=", v + "A", " " + v, v + "\n"}
		for _, c := range alphabet { // the last character carries two bits that decode to nothing
			if other := v[:42] + string(c); other != v {
				out = append(out, other)
			}
		}
		return out
	}
	for _, bad := range spellings(a.Sig) {
		if s.verify(Signed{Cover: a.Cover, Sig: bad}, persistence.KindTrack, 1) {
			t.Errorf("the signature %q verifies, it is %q", bad, a.Sig)
		}
	}
	for _, bad := range spellings(a.Cover) {
		if s.verify(Signed{Cover: bad, Sig: a.Sig}, persistence.KindTrack, 1) || s.names(Signed{Cover: bad}, persistence.KindTrack, 1, mbidA) {
			t.Errorf("the cover %q is accepted, it is %q", bad, a.Cover)
		}
	}
}

// What is signed can't run into each other: no two different purposes, kinds, ids or values have the same bytes.
func TestSignedMessageIsUnambiguous(t *testing.T) {
	seen := map[string]bool{}
	for _, purpose := range []string{forCover, forAddress} {
		for _, kind := range []persistence.Kind{persistence.KindRelease, persistence.KindTrack, persistence.KindArtist, "release1", ""} {
			for _, id := range []int64{0, 1, 11, 256, '1', math.MaxInt64, math.MinInt64} {
				for _, value := range []string{"", "1", "11", mbidA, "\x00", "\x00" + mbidA} {
					seen[string(message(purpose, kind, id, value))] = true
				}
			}
		}
	}
	if len(seen) != 2*5*7*6 {
		t.Errorf("%d different messages, want %d", len(seen), 2*5*7*6)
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
	old := before.address(persistence.KindArtist, 3, mbidA)
	if err := f.svc.RotateKey(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := f.svc.signer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after.verify(old, persistence.KindArtist, 3) {
		t.Error("an address signed with the old key still verifies")
	}
	if !after.verify(after.address(persistence.KindArtist, 3, mbidA), persistence.KindArtist, 3) {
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
	signed := f.svcSign(KindTrack, 7, mbidA)
	path := "/api/art/track/7?cover=" + signed.Cover + "&sig=" + signed.Sig + "&size="
	want := Address{Small: path + "small", Large: path + "large"}
	if got == nil || *got != want || strings.Contains(path, mbidA) {
		t.Fatalf("%+v, want %+v without the MBID", got, want)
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

func (f *fixture) svcSign(kind Kind, id int64, mbid string) Signed {
	f.t.Helper()
	s, err := f.svc.signer(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return s.address(kind, id, mbid)
}
