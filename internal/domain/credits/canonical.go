package credits

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MBArtist is one entry of LB's MusicBrainz artist list (`mbid_mapping.artists`). These are the three keys LB sends
// (checked against a real export, ADR-0008 amendment); other keys are dropped.
type MBArtist struct {
	CreditName string `json:"artist_credit_name"`
	MBID       string `json:"artist_mbid"`
	JoinPhrase string `json:"join_phrase"`
}

// errNotList is returned for JSON that is not a list of the expected element type. It never quotes the input.
var errNotList = errors.New("credits: not a JSON list of the expected type")

// CanonicalNames serializes a list of names (`artist_names`, `title_feats`) canonically (ADR-0008): compact, no
// HTML escaping, list order kept, ” for an absent or empty list. Equal lists always give equal strings.
func CanonicalNames(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return encode(names)
}

// CanonicalMBArtists serializes a MusicBrainz artist list canonically: objects with artist_credit_name, artist_mbid
// and join_phrase in that order, compact, no HTML escaping, ” for an absent or empty list.
func CanonicalMBArtists(list []MBArtist) string {
	if len(list) == 0 {
		return ""
	}
	return encode(list)
}

// ParseNames reads a JSON list of strings in any spelling (whitespace, escapes). ”, 'null' and '[]' are an absent
// list (nil). Anything else that is not a list of strings is an error.
func ParseNames(s string) ([]string, error) {
	var raw []json.RawMessage
	if absent, err := decodeList(s, &raw); absent || err != nil {
		return nil, err
	}
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		var name string
		if bytes.Equal(r, []byte("null")) || json.Unmarshal(r, &name) != nil {
			return nil, errNotList
		}
		out = append(out, name)
	}
	return out, nil
}

// ParseMBArtists reads a MusicBrainz artist list in any spelling (key order, whitespace, unknown keys); a null MBID
// or join phrase reads as ”. ”, 'null' and '[]' are an absent list (nil).
func ParseMBArtists(s string) ([]MBArtist, error) {
	var raw []json.RawMessage
	if absent, err := decodeList(s, &raw); absent || err != nil {
		return nil, err
	}
	out := make([]MBArtist, 0, len(raw))
	for _, r := range raw {
		var a MBArtist
		if len(r) == 0 || r[0] != '{' || json.Unmarshal(r, &a) != nil {
			return nil, errNotList
		}
		out = append(out, a)
	}
	return out, nil
}

// decodeList decodes s as one JSON list into v. It reports absent for ”, 'null' and '[]'.
func decodeList(s string, v *[]json.RawMessage) (absent bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		return true, nil
	}
	dec := json.NewDecoder(strings.NewReader(s))
	if err := dec.Decode(v); err != nil || *v == nil {
		return false, errNotList
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return false, errNotList // trailing data
	}
	return len(*v) == 0, nil
}

func encode(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		// Lists of strings always encode; anything else is a programming error.
		panic(fmt.Sprintf("credits: encode canonical JSON: %v", err))
	}
	return strings.TrimSuffix(b.String(), "\n")
}
