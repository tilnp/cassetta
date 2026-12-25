package mbid_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/mbid"
)

func TestValid(t *testing.T) {
	const id = "0383dadf-2a4e-4d10-a46a-e9e041da8eb3"
	for s, want := range map[string]bool{
		id: true, "89ad4ac3-39f7-470e-963a-56509c546377": true, "": false, "x": false,
		"0383DADF-2A4E-4D10-A46A-E9E041DA8EB3": false, id + " ": false, id + "\n": false,
		"0383dadf2a4e4d10a46ae9e041da8eb3": false, "0383dadf-2a4e-4d10-a46a-e9e041da8eb": false,
		"g383dadf-2a4e-4d10-a46a-e9e041da8eb3": false, "0383dadf-2a4e-4d10-a46a+e9e041da8eb3": false,
		"../../../../../../../../../etc/passwd": false,
	} {
		if got := mbid.Valid(s); got != want {
			t.Errorf("Valid(%q) = %v", s, got)
		}
	}
}
