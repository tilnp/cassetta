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
	// Discard closes and deletes it. A database that has replaced the live one is discarded too: only a copy of it did.
	Discard() error
}

// Replacer replaces the whole database.
type Replacer interface {
	// FreshDatabase makes an empty database with this binary's schema in dir, on the live one's file system.
	FreshDatabase(ctx context.Context, dir string) (FreshDatabase, error)
	// Replace makes the live database a copy of from, which FreshDatabase made, in one transaction: on any error the live one is as
	// it was. The live one keeps its sessions and the fingerprint of the admin's password, and db_generation becomes higher than
	// both. What it held before stays at safetyCopy, a path, unless there was no account. errs.ErrNotEnoughSpace when the disk
	// has too little room, before anything is changed.
	Replace(ctx context.Context, from FreshDatabase, safetyCopy string) error
}
