# 0019. Backup format

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-cover-art))
- **Date:** 2026-12-04

## Context

The admin needs a backup they can download, and a restore. Restoring an uploaded SQLite file would mean opening an
untrusted database file (a large attack surface) and would tie backups to the schema version.

## Decision

- A backup is a **logical zip**: `manifest.json` (format version, app version, created at, per-table row counts and
  SHA-256 checksums) plus one NDJSON file per table.
- Contents: accounts, listens (submitted, LB mapping and resolved columns), entities, keys, credits, credit
  overrides, settings, themes, art overrides, pins, dismissals, track release rules and the applied changeset
  history. Not included: sessions and the image
  cache (rebuildable), the admin credential (env).
- **Restore** streams the zip with the same limits as the import (ADR-0018) into a **fresh database**, validates
  counts and checksums, runs migrations (older format versions are converted) and the invariant checks, then swaps
  it in atomically. The live database is untouched until the swap. An uploaded SQLite file is never opened. Restore
  takes the global job lock (ADR-0017), runs `ANALYZE` (ADR-0003) and bumps `db_generation` (ADR-0013).
- **Format versions per milestone:** from M9 on, every milestone that adds or changes a table bumps the backup
  format version in the same change, adds the table to the backup, and adds a test that restores a backup of the
  previous format version.

## Consequences

- Backups survive schema changes through format versions.
- Restore needs free disk for a second database during the swap.

## Amendment (2026-12-25): cover art

Owner decisions at the start of M12 (ADR-0022). A backup leaves out:

- `/data/cache/art`: covers are fetched again when they are shown;
- the key that signs cover addresses (`settings.art_key`): a restore makes a new one, so old addresses stop working;
- the three cover tables: a restore recomputes them from the listens.

M12 lands before the backup, so there is no older format version to convert. "Art overrides" in the list above are the admin's own
choices of a cover, which come with M11.
