package keys_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

// TestWholeTitleTags: when stripping would leave nothing, the unstripped fold is the key (ADR-0010), and a track
// keeps no feat. parts, since nothing was stripped.
func TestWholeTitleTags(t *testing.T) {
	checkTrack(t, []trackCase{
		{in: "Remastered", key: "remastered"},
		{in: "(Remastered)", key: "(remastered)"},
		{in: "Bonus Track", key: "bonus track"},
		{in: "(Bonus Track)", key: "(bonus track)"},
		{in: "(feat. X)", key: "(feat. x)"},
		{in: "(feat. X) [Remastered]", key: "(feat. x) [remastered]"},
		{in: "", key: ""},
		{in: "   ", key: ""},
	})
	checkRelease(t, map[string]string{
		"(Deluxe Edition)":       "(deluxe edition)",
		"Remastered":             "remastered",
		"[Remastered] (Deluxe)":  "[remastered] (deluxe)",
		"EP":                     "ep",
		"(EP)":                   "(ep)",
		"The Paradise Edition":   "the paradise edition",
		"(The Paradise Edition)": "(the paradise edition)",
		"":                       "",
	})
	if got := keys.Track("(feat. X)").Feats; got != nil {
		t.Errorf("whole-title feat. part returned feats %q, want none", got)
	}
}
