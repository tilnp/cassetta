package persistence

import "context"

// FreshDatabase is a database that a restore fills and checks before it replaces the live one (ADR-0019). Nobody else sees it.
type FreshDatabase interface {
	Writer
	Maintainer
	AccountStore
	SettingsStore
	CoverStore
	Checker
	// AddSyncRun stores a sync run that has ended, under a new id.
	AddSyncRun(ctx context.Context, r SyncRun) error
	// NameFullDisk adds errs.ErrNotEnoughSpace to err, an error of using the database, if it says that the disk is full.
	NameFullDisk(err error) error
	// Discard closes and deletes it. A database that has replaced the live one is discarded too: only a copy of it did.
	Discard() error
}

// Replacer replaces the whole database.
type Replacer interface {
	// FreshDatabase makes an empty database with this binary's schema in dir, on the live one's file system.
	FreshDatabase(ctx context.Context, dir string) (FreshDatabase, error)
	// SpaceToReplace is about how many bytes must be free on the disk to make a fresh database of the given size and replace the live
	// one with it.
	SpaceToReplace(ctx context.Context, freshBytes int64) (int64, error)
	// Replace makes the live database a copy of from, which FreshDatabase made, in one transaction: on any error the live one is as
	// it was. The live one keeps its sessions and the fingerprint of the admin's password, and db_generation becomes higher than
	// both. errs.ErrAccountChanged when its account isn't opts.Account any more, errs.ErrNotEnoughSpace when the disk has too
	// little room: both before anything is changed.
	Replace(ctx context.Context, from FreshDatabase, opts ReplaceOptions) error
}

// ReplaceOptions are what Replace needs to know.
type ReplaceOptions struct {
	// Account is the username of the live database's current account; "" when it has none.
	Account string
	// SafetyCopy is the path where what the live database held stays, unless it had no account.
	SafetyCopy string
}

// UnplacedSuffix ends the name of a complete safety copy until its swap has committed. One that a crash left belongs in the place of
// SafetyCopy: the swap may have committed.
const UnplacedSuffix = ".new"
