package sqlite

import (
	"context"
	"strconv"

	"github.com/tilnp/cassetta/internal/persistence"
)

// SetBulkExec replaces the statement runner of AfterBulkWrite, so a test can record what runs.
func SetBulkExec(s *Store, exec func(ctx context.Context, query string) error) { s.bulkExec = exec }

// SetChunkSize sets how many rows a chunked read takes at a time.
func SetChunkSize(n int64) (restore func()) {
	old := chunkSize
	chunkSize = n
	return func() { chunkSize = old }
}

// SetAfterRank runs fn in TopTracks between its rank query and the next one (the credit vote or the count), so a
// test can cancel the context or write in between.
func SetAfterRank(s *Store, fn func(ctx context.Context)) { s.afterRank = fn }

// CoverRows is the query EachCover runs for a kind.
func CoverRows(kind persistence.Kind) string { return coverRows[kind] }

// SetAfterCopy runs fn after every step of Replace's two copies, "safety copy" and "swap", with the number of pages still to
// come.
func SetAfterCopy(s *Store, fn func(what string, remaining int)) { s.afterCopy = fn }

// SetFreeSpace makes Replace find n free bytes on the disk.
func SetFreeSpace(s *Store, n int64) { s.freeSpace = func(string) (int64, error) { return n, nil } }

// Replace replaces s, whatever its account, with a database a test has filled.
func Replace(ctx context.Context, s *Store, from *DB, safetyCopy string) error {
	account, err := currentUsername(ctx, s.db.Read)
	if err != nil {
		return err
	}
	return s.Replace(ctx, &Fresh{Store: NewStore(from, EmbeddedMigrations()), db: from}, persistence.ReplaceOptions{Account: account, SafetyCopy: safetyCopy})
}

// SetMaxPages makes a fresh database full at n pages, as on a full disk.
func SetMaxPages(ctx context.Context, f persistence.FreshDatabase, n int) error {
	_, err := f.(*Fresh).db.Write.ExecContext(ctx, "PRAGMA max_page_count = "+strconv.Itoa(n))
	return err
}

// MakePrivateWith is MakePrivate on a file system whose chmod is the given one.
var MakePrivateWith = makePrivate

// PlantSession stores a session whatever the password is, also without one.
func PlantSession(ctx context.Context, s *Store, se persistence.Session) error {
	return s.finish(ctx, func(ctx context.Context, t *Tx) error { return createSession(ctx, t, se) })
}
