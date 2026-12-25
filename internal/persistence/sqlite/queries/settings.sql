-- name: Setting :one
SELECT value FROM settings WHERE key = ?;

-- name: SetSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: SeedSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT (key) DO NOTHING;

-- name: BumpGeneration :exec
INSERT INTO settings (key, value) VALUES ('db_generation', '1')
ON CONFLICT (key) DO UPDATE SET value = CAST(CAST(settings.value AS INTEGER) + 1 AS TEXT);

-- name: DeleteSetting :exec
DELETE FROM settings WHERE key = ?;

-- name: AllSettings :many
SELECT key, value FROM settings;
