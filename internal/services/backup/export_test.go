package backup

import (
	"context"
	"log/slog"

	"github.com/tilnp/cassetta/internal/backupfile"
	"github.com/tilnp/cassetta/internal/persistence"
)

// SettingLists are the settings in a backup and those left out.
func SettingLists() (kept, left []string) { return keptSettings, leftSettings }

// UploadError is what Start makes of an upload that failed.
var UploadError = uploadError

// Fill reads a backup into a fresh database.
func Fill(ctx context.Context, a *backupfile.Archive, db persistence.FreshDatabase) error {
	return fill(ctx, a, db, slog.New(slog.DiscardHandler), func(int64) {})
}

// Derive makes a filled database complete.
func Derive(ctx context.Context, db persistence.FreshDatabase) error {
	return derive(ctx, db, slog.New(slog.DiscardHandler))
}
