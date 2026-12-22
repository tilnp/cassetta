// Package ingest stores listens from an import or a sync (ADR-0006, ADR-0017): it validates and resolves them,
// finds or creates their catalog entities and inserts them, all through one path, IngestBatch.
package ingest

import (
	"context"
	"strings"
	"time"

	"github.com/tilnp/cassetta/internal/domain/resolve"
	"github.com/tilnp/cassetta/internal/persistence"
)

// resolver finds or creates the catalog entities of one batch's resolved listens inside its transaction
// (ADR-0007): an entity is found by its match key, else created with the spelling that brought the key. Lookups are
// cached for the batch; the cache dies with the transaction, so a rollback leaves nothing stale.
type resolver struct {
	ctx      context.Context
	tx       persistence.Tx
	now      time.Time
	artists  map[string]persistence.Entity // by artist key
	credits  map[resolve.CreditIdentity]int64
	tracks   map[scopedKey]persistence.Entity
	releases map[scopedKey]persistence.Release
	mbids    map[entityMBID]bool // recorded in this batch
}

type entityMBID struct {
	kind persistence.Kind
	id   int64
	mbid string
}

// scopedKey is a track or release key under its scope artist.
type scopedKey struct {
	scope int64
	key   string
}

func newResolver(ctx context.Context, tx persistence.Tx, now time.Time) *resolver {
	r := &resolver{ctx: ctx, tx: tx, now: now}
	r.empty()
	return r
}

// empty forgets every cached lookup: the next ones read the transaction again.
func (r *resolver) empty() {
	r.artists = map[string]persistence.Entity{}
	r.credits = map[resolve.CreditIdentity]int64{}
	r.tracks = map[scopedKey]persistence.Entity{}
	r.releases = map[scopedKey]persistence.Release{}
	r.mbids = map[entityMBID]bool{}
}

// cached is how many lookups are cached.
func (r *resolver) cached() int {
	return len(r.artists) + len(r.credits) + len(r.tracks) + len(r.releases) + len(r.mbids)
}

// artist is the artist that a's key belongs to, created when no artist has it.
func (r *resolver) artist(a resolve.Artist) (persistence.Entity, error) {
	if e, ok := r.artists[a.Key]; ok {
		return e, nil
	}
	e, found, err := r.tx.ArtistByKey(r.ctx, a.Key)
	if err != nil {
		return persistence.Entity{}, err
	}
	if !found {
		if e, err = r.tx.CreateArtist(r.ctx, a.Key, a.Name, r.now); err != nil {
			return persistence.Entity{}, err
		}
	}
	r.artists[a.Key] = e
	return e, nil
}

// credit is the credit of res's identity (ADR-0008), created with its artists when no credit has it. After a
// merge two credited names can belong to one artist: it keeps one row, at its first position.
func (r *resolver) credit(res resolve.Resolved) (int64, error) {
	if id, ok := r.credits[res.Credit]; ok {
		return id, nil
	}
	id, found, err := r.tx.CreditByIdentity(r.ctx, res.Credit)
	if err != nil {
		return 0, err
	}
	if !found {
		c := persistence.NewCredit{Identity: res.Credit, MBMatch: res.MBMatch.String()}
		seen := map[int64]bool{}
		names := make([]string, 0, len(res.Artists))
		for _, a := range res.Artists {
			e, err := r.artist(a)
			if err != nil {
				return 0, err
			}
			if seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			c.Artists = append(c.Artists, persistence.CreditArtist{ArtistID: e.ID, CreditedName: a.Name, MBID: a.MBID})
			names = append(names, a.Name)
		}
		c.DisplayName = strings.Join(names, ", ")
		if id, err = r.tx.CreateCredit(r.ctx, c); err != nil {
			return 0, err
		}
		// An artist's MBIDs are its credited ones, so they are recorded with the credit that brings them.
		for _, a := range c.Artists {
			if err := r.addMBID(persistence.KindArtist, a.ArtistID, a.MBID); err != nil {
				return 0, err
			}
		}
	}
	r.credits[res.Credit] = id
	return id, nil
}

// trackAndRelease are the track of res, keyed under its primary artist, and its release, keyed under its album
// artist (nil without a release name), created when missing (ADR-0009). A release is marked a compilation when
// this listen resolves its album artist to Various Artists.
func (r *resolver) trackAndRelease(res resolve.Resolved) (persistence.Entity, *persistence.Release, error) {
	primary, err := r.artist(res.Primary())
	if err != nil {
		return persistence.Entity{}, nil, err
	}
	tk := scopedKey{primary.ID, res.Track.Key}
	track, ok := r.tracks[tk]
	if !ok {
		var found bool
		if track, found, err = r.tx.TrackByKey(r.ctx, tk.scope, tk.key); err != nil {
			return persistence.Entity{}, nil, err
		}
		if !found {
			if track, err = r.tx.CreateTrack(r.ctx, tk.scope, tk.key, res.Track.Title, r.now); err != nil {
				return persistence.Entity{}, nil, err
			}
		}
		r.tracks[tk] = track
	}
	if res.Release == nil {
		return track, nil, nil
	}
	rel, err := r.release(*res.Release)
	return track, rel, err
}

func (r *resolver) release(res resolve.Release) (*persistence.Release, error) {
	album, err := r.artist(res.AlbumArtist)
	if err != nil {
		return nil, err
	}
	rk := scopedKey{album.ID, res.Key}
	rel, ok := r.releases[rk]
	if !ok {
		var found bool
		if rel, found, err = r.tx.ReleaseByKey(r.ctx, rk.scope, rk.key); err != nil {
			return nil, err
		}
		if !found {
			if rel, err = r.tx.CreateRelease(r.ctx, rk.scope, rk.key, res.Title, res.IsCompilation, r.now); err != nil {
				return nil, err
			}
		}
	}
	if res.IsCompilation && !rel.IsCompilation {
		if _, err := r.tx.SetCompilation(r.ctx, rel.ID, true); err != nil {
			return nil, err
		}
		rel.IsCompilation = true
	}
	r.releases[rk] = rel
	return &rel, nil
}

// addMBIDs records a listen's track MBID (its recording_mbid) and release MBID (the submitter's
// release_group_mbid); "" or a malformed MBID adds nothing.
func (r *resolver) addMBIDs(track persistence.Entity, rel *persistence.Release, recordingMBID, releaseGroupMBID string) error {
	if err := r.addMBID(persistence.KindTrack, track.ID, recordingMBID); err != nil {
		return err
	}
	if rel == nil {
		return nil
	}
	return r.addMBID(persistence.KindRelease, rel.ID, releaseGroupMBID)
}

func (r *resolver) addMBID(kind persistence.Kind, id int64, mbid string) error {
	k := entityMBID{kind, id, mbid}
	if !isMBID(mbid) || r.mbids[k] {
		return nil
	}
	if err := r.tx.AddMBID(r.ctx, kind, id, mbid); err != nil {
		return err
	}
	r.mbids[k] = true
	return nil
}

// isMBID reports whether s is an MBID in MusicBrainz's canonical form: a lowercase UUID with dashes. Only those
// become entity attributes (they end up in URLs, ADR-0022); the listen keeps whatever its source sent.
func isMBID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}
