package ingest

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/quick"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/check"
)

// batch is one IngestBatch call.
type batch struct {
	account int64
	origin  listen.Origin
	listens []listen.Raw
}

// scenario is a random sequence of batches: few identities (so copies collide, with other submitted columns or a
// new mapping), spellings that fold alike, multi-artist and feat. credits, Various Artists by name and by MBID,
// rejected listens, both origins and both accounts.
type scenario []batch

var (
	propArtists        = []string{"Air", "AIR", "air", "Daft Punk", "DAFT PUNK", "A, B", "a, b", "B", "Tyler, The Creator", "X feat. Y", "Various Artists"}
	propTracks         = []string{"One", "ONE", "One (Remastered)", "Two (feat. Z)", "two (feat. z)", "Three"}
	propReleases       = []string{"", "Hits", "HITS", "Hits (Deluxe Edition)", "Single - Single"}
	propReleaseArtists = []string{"", "Various Artists", "VA", "Air", "AIR, B"}
	propMBIDs          = []string{"", mbidA, mbidRec, mbidRG, resolve.VariousArtistsMBID}
	propMBNames        = []string{"Air", "VA", "Z", "A", "Various Artists"}
)

func pick[T any](r *rand.Rand, from []T) T { return from[r.Intn(len(from))] }

// Generate implements quick.Generator.
func (scenario) Generate(r *rand.Rand, _ int) reflect.Value {
	var s scenario
	for range 1 + r.Intn(5) {
		b := batch{account: int64(1 + r.Intn(2)), origin: pick(r, []listen.Origin{listen.OriginAPI, listen.OriginExport})}
		for range 1 + r.Intn(10) {
			b.listens = append(b.listens, genListen(r))
		}
		s = append(s, b)
	}
	return reflect.ValueOf(s)
}

func genListen(r *rand.Rand) listen.Raw {
	l := listen.Raw{
		ListenedAt: json.Number(fmt.Sprint(1_700_000_000 + r.Intn(8))), RecordingMSID: pick(r, []string{"m1", "m2"}),
		ArtistName: pick(r, propArtists), TrackName: pick(r, propTracks), ReleaseName: pick(r, propReleases),
		ReleaseArtistName: pick(r, propReleaseArtists), DurationMS: int64(r.Intn(3)) * 1000,
	}
	if r.Intn(4) == 0 {
		l.ArtistNames = []string{"A", "B"}
	}
	if r.Intn(4) == 0 {
		l.ReleaseGroupMBID = pick(r, propMBIDs)
	}
	if r.Intn(3) > 0 {
		l.Mapping = listen.Mapping{
			RecordingMBID: pick(r, propMBIDs), ArtistMBIDs: []string{pick(r, propMBIDs)},
			MBArtists: []credits.MBArtist{{CreditName: pick(r, propMBNames), MBID: pick(r, propMBIDs)}},
		}
	}
	switch r.Intn(20) {
	case 0:
		l.ArtistName = " "
	case 1:
		l.ListenedAt = "1700000000.5"
	}
	return l
}

func (s scenario) String() string {
	var b strings.Builder
	for _, x := range s {
		fmt.Fprintf(&b, "batch account %d %s:\n", x.account, x.origin)
		for _, l := range x.listens {
			fmt.Fprintf(&b, "  %s %s %q %q %q %q %q %+v\n", l.ListenedAt, l.RecordingMSID, l.ArtistName, l.TrackName,
				l.ReleaseName, l.ReleaseArtistName, l.ArtistNames, l.Mapping)
		}
	}
	return b.String()
}

// ingestAll stores the batches as one job does: it recounts the names once, at the end.
func (f fixture) ingestAll(t *testing.T, s scenario) {
	t.Helper()
	for _, b := range s {
		if _, err := f.svc.IngestBatch(t.Context(), b.account, b.origin, b.listens); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.Recount(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// ingestEach stores each batch as a job of its own, recounting after it.
func (f fixture) ingestEach(t *testing.T, s scenario) {
	t.Helper()
	for _, b := range s {
		f.ingest(t, b.account, b.origin, b.listens...)
	}
}

// TestIngestProperties (ADR-0023, ADR-0028), for random scenarios:
//   - ingest leaves no invariant violation;
//   - re-ingesting the stored listens, in any order and origin, changes no row (ids and db_generation included);
//   - replaying the original batches changes no catalog row: their stale sync copies re-map listens back and forth,
//     so a credit can come back under another id, but nothing else differs;
//   - the catalog equals one rebuilt from the stored listens, ingested into a fresh database in another order, with the
//     names recounted after every batch instead of once at the end.
func TestIngestProperties(t *testing.T) {
	prop := func(s scenario) bool {
		f := newFixture(t)
		f.ingestAll(t, s)
		if v, err := check.Run(t.Context(), f.store); err != nil || len(v) > 0 {
			t.Errorf("violations %+v, %v", v, err)
			return false
		}
		rows, cat := allRows(t, f.db), catalog(t, f.db)
		r := rand.New(rand.NewSource(int64(len(rows)))) //nolint:gosec // test data: testing/quick works with math/rand
		stored := reshuffled(t, f.db, r)
		f.ingestAll(t, stored)
		if after := allRows(t, f.db); !slices.Equal(rows, after) {
			t.Errorf("re-ingesting the stored listens changed rows:\n%s", diff(rows, after))
			return false
		}
		f.ingestAll(t, s)
		if after := catalog(t, f.db); !slices.Equal(cat, after) {
			t.Errorf("replaying the batches changed the catalog:\n%s", diff(cat, after))
			return false
		}
		rebuilt := newFixture(t)
		rebuilt.svc.maxCached = 1 // the caches emptied after nearly every listen: they change nothing
		rebuilt.ingestEach(t, reshuffled(t, f.db, r))
		if b := catalog(t, rebuilt.db); !slices.Equal(cat, b) {
			t.Errorf("incremental and rebuilt catalogs differ:\n%s", diff(cat, b))
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 40}); err != nil {
		t.Fatal(err)
	}
}

// reshuffled turns the stored listens back into batches: shuffled, split differently, one origin and account each.
func reshuffled(t *testing.T, db *sqlite.DB, r *rand.Rand) scenario {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), `SELECT account_id, origin, listened_at, recording_msid,
		ifnull(inserted_at, 0), artist_name, track_name, ifnull(release_name, ''), ifnull(release_artist_name, ''),
		ifnull(artist_names, ''), ifnull(release_group_mbid, ''), ifnull(duration_ms, 0), ifnull(recording_mbid, ''),
		ifnull(release_mbid, ''), ifnull(caa_release_mbid, ''), ifnull(artist_mbids, ''), ifnull(mb_artists, '')
		FROM listens`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var all []batch
	for rows.Next() {
		var (
			b                    batch
			l                    listen.Raw
			ts                   int64
			names, mbids, mbList string
			recording, rel, caa  string
		)
		if err := rows.Scan(&b.account, &b.origin, &ts, &l.RecordingMSID, &l.InsertedAt, &l.ArtistName, &l.TrackName,
			&l.ReleaseName, &l.ReleaseArtistName, &names, &l.ReleaseGroupMBID, &l.DurationMS, &recording, &rel, &caa,
			&mbids, &mbList); err != nil {
			t.Fatal(err)
		}
		l.ListenedAt = json.Number(fmt.Sprint(ts))
		l.Mapping = listen.Mapping{RecordingMBID: recording, ReleaseMBID: rel, CAAReleaseMBID: caa}
		var errs [3]error
		l.ArtistNames, errs[0] = credits.ParseNames(names)
		l.Mapping.ArtistMBIDs, errs[1] = credits.ParseNames(mbids)
		l.Mapping.MBArtists, errs[2] = credits.ParseMBArtists(mbList)
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		b.listens = []listen.Raw{l}
		all = append(all, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	var s scenario
	for _, b := range all {
		if n := len(s); n > 0 && s[n-1].account == b.account && s[n-1].origin == b.origin && r.Intn(3) > 0 {
			s[n-1].listens = append(s[n-1].listens, b.listens...)
			continue
		}
		s = append(s, b)
	}
	return s
}

// allRows is every row of every table, as text, settings included.
func allRows(t *testing.T, db *sqlite.DB) []string {
	t.Helper()
	var out []string
	for _, table := range sqlStrings(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table'
		AND name NOT LIKE 'sqlite_%' AND name != 'goose_db_version' ORDER BY name`) {
		out = append(out, tableRows(t, db, table)...)
	}
	slices.Sort(out)
	return out
}

func tableRows(t *testing.T, db *sqlite.DB, table string) []string {
	t.Helper()
	rows, err := db.Read.QueryContext(t.Context(), "SELECT * FROM "+table) //nolint:gosec // a name from sqlite_schema
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, table+fmt.Sprintf(" %v", vals))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Natural refs, so two databases compare without ids: an artist by its keys, a track or release by its scoped
// keys, a credit by its identity.
const (
	artistRef = `(SELECT group_concat(key, '|' ORDER BY key) FROM artist_keys WHERE artist_id = %s)`
	scopedRef = `(SELECT group_concat(` + `(SELECT group_concat(key, '|' ORDER BY key) FROM artist_keys WHERE artist_id = k.scope_artist_id)` + ` || '/' || k.key, ';' ORDER BY k.key, k.scope_artist_id) FROM %s k WHERE k.%s = %s)`
	creditRef = `(SELECT raw_name || '#' || artist_names || '#' || mb_artists || '#' || title_feats FROM credits WHERE id = %s)`
	mbidsOf   = `ifnull((SELECT group_concat(mbid, ',' ORDER BY mbid) FROM entity_mbids WHERE kind = '%s' AND entity_id = %s), '')`
)

// catalog is the derived state in natural refs: every listen with its entities, and every entity with its names,
// flags, keys, credits and MBIDs.
func catalog(t *testing.T, db *sqlite.DB) []string {
	t.Helper()
	trackRef := func(id string) string { return fmt.Sprintf(scopedRef, "track_keys", "track_id", id) }
	releaseRef := func(id string) string { return fmt.Sprintf(scopedRef, "release_keys", "release_id", id) }
	queries := []string{
		`SELECT 'listen ' || account_id || ' ' || listened_at || ' ' || recording_msid || ' ' || quote(origin) || ' ' ||
			local_ts || ' ' || excluded || ' ' || quote(recording_mbid) || ' ' || quote(mb_artists) || ' ' ||
			` + trackRef("l.track_id") + ` || ' ' || ifnull(` + releaseRef("l.release_id") + `, '-') || ' ' ||
			` + fmt.Sprintf(creditRef, "l.credit_id") + ` FROM listens l`,
		`SELECT 'artist ' || ` + fmt.Sprintf(artistRef, "a.id") + ` || ' ' || quote(name) || ' ' || visibility || ' ' ||
			` + fmt.Sprintf(mbidsOf, "artist", "a.id") + ` FROM artists a`,
		`SELECT 'track ' || ` + trackRef("x.id") + ` || ' ' || ` + fmt.Sprintf(artistRef, "x.artist_id") + ` || ' ' ||
			quote(title) || ' ' || ` + fmt.Sprintf(mbidsOf, "track", "x.id") + ` FROM tracks x`,
		`SELECT 'release ' || ` + releaseRef("x.id") + ` || ' ' || ` + fmt.Sprintf(artistRef, "x.artist_id") + ` || ' ' ||
			quote(title) || ' ' || is_compilation || ' ' || ` + fmt.Sprintf(mbidsOf, "release", "x.id") + ` FROM releases x`,
		`SELECT 'credit ' || ` + fmt.Sprintf(creditRef, "c.id") + ` || ' ' || quote(display_name) || ' ' || mb_match ||
			' ' || ` + fmt.Sprintf(artistRef, "c.primary_artist_id") + ` || ' ' || (SELECT group_concat(ca.position ||
			'=' || ` + fmt.Sprintf(artistRef, "ca.artist_id") + ` || ':' || quote(ca.credited_name) || ':' ||
			quote(ca.mbid), ' ' ORDER BY ca.position) FROM credit_artists ca WHERE ca.credit_id = c.id) FROM credits c`,
	}
	var out []string
	for _, q := range queries {
		out = append(out, sqlStrings(t, db, q)...)
	}
	slices.Sort(out)
	return out
}

// diff lists the lines only one side has.
func diff(a, b []string) string {
	var out strings.Builder
	for _, x := range a {
		if !slices.Contains(b, x) {
			fmt.Fprintf(&out, "- %s\n", x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			fmt.Fprintf(&out, "+ %s\n", x)
		}
	}
	return out.String()
}
