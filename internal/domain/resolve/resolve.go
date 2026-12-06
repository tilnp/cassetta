// Package resolve turns one raw listen into the keys of its catalog entities (ADR-0007/0008/0009/0010): the credit
// identity and its artists, the track key and the release key. It is pure: persistence finds or creates the rows
// for these keys. Resolution depends only on the listen and the rules, never on other listens or their order, so
// incremental ingest and a rebuild agree (ADR-0028).
package resolve

import (
	"errors"
	"strings"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/keys"
)

// Errors for listens without an identity; ingest rejects and counts them per reason (ADR-0006).
var (
	ErrBlankArtist = errors.New("resolve: blank artist name")
	ErrBlankTrack  = errors.New("resolve: blank track name")
)

// Input is a listen's raw columns as stored (ADR-0006): submitted and LB mapping.
type Input struct {
	ArtistName  string   // track_metadata.artist_name
	TrackName   string   // track_metadata.track_name
	ArtistNames []string // additional_info.artist_names, the submitter's list
	ReleaseName string   // track_metadata.release_name; '' when none
	// ReleaseArtistName is additional_info.release_artist_name (release_artist_names joined with ", " when only
	// the list was sent); '' when none.
	ReleaseArtistName string
	MBArtists         []credits.MBArtist // mbid_mapping.artists, the MusicBrainz list

	// Attributes only: they never change a key (ADR-0007, ADR-0009).
	ReleaseGroupMBID string // additional_info.release_group_mbid
	RecordingMBID    string // mbid_mapping.recording_mbid
	ReleaseMBID      string // mbid_mapping.release_mbid
}

// Artist is a credited artist with its match key.
type Artist struct {
	Name string // as credited
	MBID string // from the MusicBrainz list, when it supplied the artist
	Key  string // artist_keys.key
}

// CreditIdentity is the UNIQUE key of a credit (ADR-0008), with the JSON columns in canonical form.
type CreditIdentity struct {
	RawName     string
	ArtistNames string
	MBArtists   string
	TitleFeats  string
}

// Track is the listen's track: a song across releases, keyed under its primary artist (ADR-0009).
type Track struct {
	ScopeKey string // the primary artist's key (track_keys.scope_artist_id)
	Key      string // the track title key (track_keys.key)
	Title    string // the raw title, a display-name candidate
}

// VariousArtistsMBID is MusicBrainz's "Various Artists": an ordinary artist whose releases are compilations.
const VariousArtistsMBID = "89ad4ac3-39f7-470e-963a-56509c546377"

// variousArtistsKey is the key of the name "Various Artists".
var variousArtistsKey = keys.Fold("Various Artists")

// Release is the listen's release, keyed under its album artist (ADR-0009).
type Release struct {
	AlbumArtist   Artist
	ScopeKey      string // the album artist's key (release_keys.scope_artist_id)
	Key           string // the release title key of the submitted release name (release_keys.key)
	Title         string // the raw release name, a display-name candidate
	IsCompilation bool   // the album artist is Various Artists, by name or MBID
}

// Resolved is everything ingest needs to find or create a listen's entities.
type Resolved struct {
	Credit  CreditIdentity
	Artists []Artist // credited artists in order; the first is the primary artist; never empty
	Track   Track
	Release *Release // nil when the listen has no submitted release name
	// MBMatch is how LB's MusicBrainz list compares with Artists; stored with the credit for merge suggestions.
	MBMatch credits.MBMatch
	// NeverSplitSuggestions are the LB names that appear whole in a string this listen splits (artist field, title
	// feat. parts, release artist), once each by fold; nil when none. For the suggestions UI (iteration 3).
	NeverSplitSuggestions []string
}

// Primary is the credit's primary artist (credits.primary_artist_id).
func (r Resolved) Primary() Artist { return r.Artists[0] }

// CreditDisplay is the credit's display name: the credited names joined with ", ".
func (r Resolved) CreditDisplay() string {
	names := make([]string, len(r.Artists))
	for i, a := range r.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// Blank reports whether a name has no identity: its identity fold is empty (only spaces and invisible format
// characters). A blank release name means no release, a blank release artist the primary artist.
func Blank(name string) bool { return keys.Fold(name) == "" }

// Listen resolves one listen under the given credit rules. A blank artist or track name is an error
// (ErrBlankArtist, ErrBlankTrack): it has no identity to resolve.
func Listen(in Input, rules credits.Rules) (Resolved, error) {
	if keys.Fold(in.ArtistName) == "" {
		return Resolved{}, ErrBlankArtist
	}
	if keys.Fold(in.TrackName) == "" {
		return Resolved{}, ErrBlankTrack
	}
	title := keys.Track(in.TrackName)
	c := rules.Credit(in.ArtistName, in.ArtistNames, in.MBArtists, title.Feats)
	out := Resolved{
		Credit: CreditIdentity{
			RawName:     in.ArtistName,
			ArtistNames: credits.CanonicalNames(in.ArtistNames),
			MBArtists:   credits.CanonicalMBArtists(in.MBArtists),
			TitleFeats:  credits.CanonicalNames(c.TitleFeats),
		},
		Artists: make([]Artist, len(c.Artists)),
		MBMatch: c.MB,
	}
	for i, a := range c.Artists {
		out.Artists[i] = Artist{Name: a.Name, MBID: a.MBID, Key: keys.Fold(a.Name)}
	}
	out.Track = Track{ScopeKey: out.Primary().Key, Key: title.Key, Title: in.TrackName}
	out.Release = release(in, out.albumArtist(in.ReleaseArtistName, in.MBArtists, rules))
	suggestions := c.NeverSplitSuggestions
	if !Blank(in.ReleaseArtistName) {
		suggestions = append(suggestions, rules.SplitSuggestions(in.ReleaseArtistName, in.MBArtists)...)
	}
	seen := map[string]bool{}
	for _, n := range suggestions {
		if k := keys.Fold(n); !seen[k] {
			seen[k] = true
			out.NeverSplitSuggestions = append(out.NeverSplitSuggestions, n)
		}
	}
	return out, nil
}

// albumArtist is the first artist of the submitted release artist string, split by the credit rules (override,
// separators, never-split), else the primary artist (ADR-0009 amendment). Like a credited artist, it takes the MBID
// of the LB entry with its identity fold: no source sends a release-artist MBID.
func (r Resolved) albumArtist(releaseArtist string, mb []credits.MBArtist, rules credits.Rules) Artist {
	if Blank(releaseArtist) {
		return r.Primary()
	}
	first, _ := rules.Artists(releaseArtist, nil, mb)
	return Artist{Name: first[0].Name, MBID: first[0].MBID, Key: keys.Fold(first[0].Name)}
}

// release keys the release by the submitted release name only, never MusicBrainz data (ADR-0009).
func release(in Input, album Artist) *Release {
	if Blank(in.ReleaseName) {
		return nil
	}
	return &Release{
		AlbumArtist:   album,
		ScopeKey:      album.Key,
		Key:           keys.Release(in.ReleaseName),
		Title:         in.ReleaseName,
		IsCompilation: album.Key == variousArtistsKey || album.MBID == VariousArtistsMBID,
	}
}
