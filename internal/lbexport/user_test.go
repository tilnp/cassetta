package lbexport_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/lbexport"
)

func username(t *testing.T, b []byte, l lbexport.Limits) (string, error) {
	t.Helper()
	a, err := lbexport.Open(bytesReader(b), int64(len(b)), l)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return a.Username()
}

func TestUsername(t *testing.T) {
	b := buildZip(t, entry{name: "user.json", data: `{"user_id": 42, "username": "rob"}`})
	got, err := username(t, b, lbexport.DefaultLimits())
	if err != nil || got != "rob" {
		t.Fatalf("Username = %q, %v", got, err)
	}
}

// An archive without a valid user.json is no ListenBrainz export.
func TestUsernameRefusesWhatIsNoExport(t *testing.T) {
	if _, err := username(t, buildZip(t, entry{name: "listens/1.jsonl", data: "x"}), lbexport.DefaultLimits()); !errors.Is(err, lbexport.ErrNotExport) {
		t.Errorf("no user.json: err = %v, want ErrNotExport", err)
	}
	for _, data := range []string{
		``, `{}`, `null`, `[]`, `"rob"`, `{"username": null}`, `{"username": 5}`, `{"username": ""}`,
		`{"username": " rob"}`, `{"username": "ro\nb"}`, `{"username": "` + strings.Repeat("r", 65) + `"}`,
		`{"username": "rob", "username": "eve"}`, `{"username": "rob"} {}`, `{"username": "rob"`,
		"{\"username\": \"r\xffb\"}", `{"username": "r\ud800b"}`, `{"Username": "rob"}`,
	} {
		b := buildZip(t, entry{name: "user.json", data: data})
		if _, err := username(t, b, lbexport.DefaultLimits()); !errors.Is(err, lbexport.ErrNotExport) {
			t.Errorf("user.json %q: err = %v, want ErrNotExport", data, err)
		}
	}
}

func TestUsernameIsBounded(t *testing.T) {
	data := `{"username": "rob"}`
	b := buildZip(t, entry{name: "user.json", data: data})
	l := limits(func(l *lbexport.Limits) { l.MaxUserJSONBytes = int64(len(data)) })
	if _, err := username(t, b, l); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	l.MaxUserJSONBytes--
	if _, err := username(t, b, l); !errors.Is(err, lbexport.ErrTooLarge) {
		t.Fatalf("over the limit: err = %v, want ErrTooLarge", err)
	}
}
