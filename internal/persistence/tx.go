package persistence

import (
	"context"
	"time"

	"github.com/tilnp/cassetta/internal/domain/resolve"
)

// Tx is one write transaction on the single writer (ADR-0003).
type Tx interface {
	// StatsChanged records that the transaction changes a statistic; its commit then bumps db_generation once, in
	// the same transaction (ADR-0013).
	StatsChanged()
	CatalogTx
	ListenTx
	NamesTx
	StaleTx
	CleanupTx
	SettingsTx
	SwapTx
}

// Writer runs write transactions and reads the cache generation.
type Writer interface {
	// Write runs fn in one write transaction: committed when fn returns nil, rolled back otherwise. fn must use
	// only tx: there is one writer connection, so another write through the store would wait for it forever.
	Write(ctx context.Context, fn func(Tx) error) error
	GenerationReader
}

// ShortWriter runs the short write transactions of requests.
type ShortWriter interface {
	// WriteShort is Writer.Write for a request that only waits a while for the writer (ADR-0015). ctx bounds that wait, also for a lock that another
	// process holds (then errs.ErrUnavailable). Once the transaction has begun it runs to its end, on the context that fn gets, so an error means that
	// nothing was stored. fn must be quick: nothing interrupts it.
	WriteShort(ctx context.Context, fn func(context.Context, Tx) error) error
}

// GenerationReader reads the cache generation.
type GenerationReader interface {
	// DBGeneration reads db_generation from the database (ADR-0013), so a bump by another process is seen too.
	DBGeneration(ctx context.Context) (int64, error)
}

// Entity is a catalog row (artist, release or track) with its display name.
type Entity struct {
	ID     int64
	Name   string // the display name (artists.name, releases.title, tracks.title)
	Locked bool   // an admin rename: ingest never changes the name
}

// CatalogTx finds and creates catalog entities by their match keys (ADR-0007). Keys come from domain/keys only.
type CatalogTx interface {
	// ArtistByKey is the artist that key belongs to; found is false when no artist has it.
	ArtistByKey(ctx context.Context, key string) (a Entity, found bool, err error)
	// CreateArtist creates an artist named name with key as its first key.
	CreateArtist(ctx context.Context, key, name string, now time.Time) (Entity, error)

	// CreditByIdentity is the credit with this identity (ADR-0008); found is false when there is none.
	CreditByIdentity(ctx context.Context, id resolve.CreditIdentity) (creditID int64, found bool, err error)
	// CreateCredit creates a credit with its artists.
	CreateCredit(ctx context.Context, c NewCredit) (int64, error)

	// TrackByKey is the track with key under its scope artist (ADR-0009: the primary artist).
	TrackByKey(ctx context.Context, scopeArtistID int64, key string) (Entity, bool, error)
	// CreateTrack creates a track of artistID with key, scoped to artistID.
	CreateTrack(ctx context.Context, artistID int64, key, title string, now time.Time) (Entity, error)
	// ReleaseByKey is the release with key under its scope artist (ADR-0009: the album artist).
	ReleaseByKey(ctx context.Context, scopeArtistID int64, key string) (Release, bool, error)
	// CreateRelease creates a release of the album artist artistID with key, scoped to artistID.
	CreateRelease(ctx context.Context, artistID int64, key, title string, compilation bool, now time.Time) (Release, error)
	// SetCompilation sets or clears a release's is_compilation; it reports whether that changed it.
	SetCompilation(ctx context.Context, releaseID int64, compilation bool) (changed bool, err error)

	// AddMBID records an MBID of an entity unless it is recorded already (ADR-0007: an attribute, never a key).
	AddMBID(ctx context.Context, kind Kind, entityID int64, mbid string) error
}

// Kind is a catalog entity kind, as stored in entity_mbids.kind.
type Kind string

// Entity kinds.
const (
	KindArtist  Kind = "artist"
	KindRelease Kind = "release"
	KindTrack   Kind = "track"
)

// Release is a release entity with its compilation flag.
type Release struct {
	Entity
	IsCompilation bool
}

// NewCredit is a credit to create (ADR-0008).
type NewCredit struct {
	Identity    resolve.CreditIdentity
	Artists     []CreditArtist // in order, distinct artists, at least one; the first is the primary artist
	DisplayName string         // the credited names joined with ", "
	MBMatch     string         // credits.MBMatch.String()
}

// CreditArtist is one credited artist (credit_artists).
type CreditArtist struct {
	ArtistID     int64
	CreditedName string
	MBID         string // "" when LB's list lent none
}
