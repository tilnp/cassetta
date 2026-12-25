package art

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

func (f *fixture) ensureKey() []byte {
	f.t.Helper()
	if err := f.svc.EnsureKey(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
	k, err := f.svc.key(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return k
}

// The key is made once: 32 random bytes, another one per database, the same after a restart, in no log line.
func TestEnsureKey(t *testing.T) {
	f, other := newFixture(t), newFixture(t)
	if _, err := f.svc.key(t.Context()); !errors.Is(err, errNoKey) || errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("the key before the first start: %v, want errNoKey", err)
	}
	gen := f.generation()
	k := f.ensureKey()
	if len(k) != 32 || bytes.Equal(k, make([]byte, 32)) {
		t.Fatalf("a key of %d bytes, zero: %v; want 32 random ones", len(k), bytes.Equal(k, make([]byte, 32)))
	}
	if again := f.ensureKey(); !bytes.Equal(k, again) {
		t.Error("the key changed on a second start")
	}
	if bytes.Equal(k, other.ensureKey()) {
		t.Error("two databases have the same key")
	}
	if g := f.generation(); g != gen {
		t.Errorf("db_generation went from %d to %d: the key changes no statistics", gen, g)
	}
	for _, shown := range []string{hex.EncodeToString(k), base64.StdEncoding.EncodeToString(k), base64.RawURLEncoding.EncodeToString(k)} {
		if strings.Contains(f.log.String(), shown) {
			t.Error("the key is in the log")
		}
	}
}

// A stored value that is no key is replaced, with a warning that doesn't quote it.
func TestEnsureKeyReplacesADamagedOne(t *testing.T) {
	for _, bad := range []string{`"c2hvcnQ="`, `"not base64!"`, `17`, `null`, `""`} {
		f := newFixture(t)
		if err := f.store.SetSetting(t.Context(), persistence.SettingArtKey, json.RawMessage(bad)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.key(t.Context()); !errors.Is(err, errDamagedKey) {
			t.Errorf("%s: %v, want errDamagedKey, which doesn't quote it", bad, err)
		}
		if k := f.ensureKey(); len(k) != 32 {
			t.Errorf("%s: replaced by a key of %d bytes", bad, len(k))
		}
		if log := f.log.String(); !strings.Contains(log, "WARN") || strings.Contains(log, "c2hvcnQ") || strings.Contains(log, "not base64") {
			t.Errorf("%s: log %q, want a warning without the value", bad, log)
		}
	}
}

func TestEnsureKeyReportsAFailedWrite(t *testing.T) {
	f := newFixture(t)
	_ = f.db.Close()
	if err := f.svc.EnsureKey(t.Context()); err == nil {
		t.Fatal("no error with the database closed")
	}
}
