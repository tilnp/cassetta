package lbexport

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"github.com/tilnp/cassetta/internal/domain/account"
)

// ErrNotExport means a zip that is no ListenBrainz export: it has no user.json naming a valid username.
var ErrNotExport = errors.New("lbexport: not a ListenBrainz export")

// Username reads the export's user.json, within its own limit, and returns the ListenBrainz username it names
// (ADR-0006: it is compared with the account the export is imported into). The object must be exactly one JSON
// object as DecodeLB reads a listen: strict, unknown members ignored.
func (a *Archive) Username() (string, error) {
	name, err := a.username()
	return name, a.zip.Blame(err, ErrNotExport)
}

func (a *Archive) username() (string, error) {
	if a.user == nil {
		return "", fmt.Errorf("%w: no user.json", ErrNotExport)
	}
	rc, err := a.zip.NewPass().OpenLimited(a.user, a.maxUserJSON)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	var u struct {
		Username *string `json:"username"`
	}
	if jsontext.Value(bytes.TrimLeft(data, " \t\r\n")).Kind() != '{' || jsonv2.Unmarshal(data, &u) != nil {
		return "", fmt.Errorf("%w: user.json is not the expected object", ErrNotExport) // never the decoder's text
	}
	if u.Username == nil || account.UsernameRule(*u.Username) != "" {
		return "", fmt.Errorf("%w: user.json names no valid username", ErrNotExport)
	}
	return *u.Username, nil
}
