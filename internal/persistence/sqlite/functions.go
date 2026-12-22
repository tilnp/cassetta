package sqlite

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"

	"modernc.org/sqlite"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// registerFunctions adds the package's SQL functions to the driver, once per process: every connection opened after it
// has them.
var registerFunctions = sync.OnceValue(func() error {
	return sqlite.RegisterDeterministicScalarFunction("cassetta_album_artist", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) { return albumArtist(args) })
})

// errAlbumArtist never quotes the arguments: a failed query's error is logged.
var errAlbumArtist = errors.New("cassetta_album_artist: bad arguments, or the credit split failed")

// albumArtist is the SQL function cassetta_album_artist(release_artist_name, rules): the album artist's name in a
// submitted release artist string, NULL for a blank one, which names none (ADR-0009). It only calls the credit split
// that resolution uses, so that SQL can group by its result; rules is credits.Rules as JSON.
func albumArtist(args []driver.Value) (name driver.Value, err error) {
	defer func() {
		if recover() != nil { // a panic must not unwind through SQLite, which would keep its locks
			name, err = nil, errAlbumArtist
		}
	}()
	doc, ok := args[1].(string)
	if !ok {
		return nil, errAlbumArtist
	}
	rules, err := parseRules(doc)
	if err != nil {
		return nil, err
	}
	raw, ok := args[0].(string)
	if !ok || resolve.Blank(raw) {
		return nil, nil
	}
	artists, _ := rules.Artists(raw, nil, nil)
	return artists[0].Name, nil
}

// parsedRules is the last rules document parsed: a query passes the same one for every row.
type parsedRules struct {
	doc   string
	rules credits.Rules
}

var lastRules atomic.Pointer[parsedRules]

func parseRules(doc string) (credits.Rules, error) {
	if p := lastRules.Load(); p != nil && p.doc == doc {
		return p.rules, nil
	}
	p := &parsedRules{doc: doc}
	if err := json.Unmarshal([]byte(doc), &p.rules); err != nil {
		return credits.Rules{}, errAlbumArtist
	}
	lastRules.Store(p)
	return p.rules, nil
}
