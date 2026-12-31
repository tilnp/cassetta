# 0019. Backup format

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-cover-art) and
  [Amendment](#amendment-2026-12-25-the-design-for-m9) and [Amendment](#amendment-2026-12-25-format-version-2)) and 2026-12-27 (see
  [Amendment](#amendment-2026-12-27-format-version-3)) and 2026-12-29 (see [Amendment](#amendment-2026-12-29-still-format-version-3) and
  [Amendment](#amendment-2026-12-29-the-password-in-the-database)) and 2026-12-30 (see [Amendment](#amendment-2026-12-30-format-version-4)) and
  2026-12-31 (see [Amendment](#amendment-2026-12-31-still-format-version-4))
- **Date:** 2026-12-04

## Context

The admin needs a backup they can download, and a restore. Restoring an uploaded SQLite file would mean opening an
untrusted database file (a large attack surface) and would tie backups to the schema version.

## Decision

- A backup is a **logical zip**: `manifest.json` (format version, app version, created at, per-table row counts and
  SHA-256 checksums) plus one NDJSON file per table.
- Contents: replaced by the design for M9 (below): accounts, listens, settings and sync runs, not the catalog. Not included: sessions and the image
  cache (rebuildable), the admin credential.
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

M12 lands before the backup, so there is no older format version to convert.

## Amendment (2026-12-25): the design for M9

Owner decisions at the start of M9. They replace the decision above where they say otherwise: the backup holds raw data only, not the
catalog, and the listens are split into several files.

**What a backup holds.** What can't be derived again: the accounts, every listen as it was received (its submitted and LB mapping columns and
its origin), the settings the admin can change, and the finished sync runs, from which the next sync knows where to go on. The catalog
(artists, releases, tracks, credits, keys, covers) is a materialization of the listens (ADR-0028), so a restore derives it again through the
one ingest path. A crafted file therefore can't plant catalog rows or references, and a change of the key rules or of the catalog's tables
doesn't touch old backups.

**What it never holds:** sessions; the admin's password hash or its fingerprint (ADR-0015); the key that signs cover
addresses; covers; the import jobs. The separators, the never-split list and the split overrides join it with the first version that
can change them.

**The format** is a zip:

| File | Content |
|---|---|
| `accounts.ndjson`, `settings.ndjson`, `sync_runs.ndjson` | one JSON object per line |
| `listens/000001.ndjson`, … | the listens in the order they were stored, at most 512 MiB per file |
| `manifest.json`, written last | the format's name and version, Cassetta's version, when it was made, and each file's lines, bytes and SHA-256 |

- **Format version 1.** A setting or a table that joins the backup bumps it. An older version is converted, with a test that restores one. A newer
  one is refused before anything is written: the problem type `backup-too-new` (ADR-0025).
- The checksums find damage, not forgery: whoever writes the file writes them too. So everything in it is checked as any other input.
- Reading is strict: an unknown file, member or setting, a missing file, another count or checksum refuses the whole backup.

**Limits**, fixed constants like the import's (ADR-0018): 1 GiB for the zip, 8 GiB unpacked, 512 MiB per file, 32 MiB per line (a sync can
store a mapping larger than the import's 1 MiB line). The unpacked total is twice the import's, since the largest import could otherwise make a
backup that can't be restored. Two limits bound what one record takes in memory, whatever its line's size: 400,000 elements in all lists of a listen
(an import's line of 1 MiB can't hold more), and 64 KiB for any other record. The sizes a manifest claims are held to the limits before they are added
up. Making a backup stops with an error at the same limits, so a finished one can always be restored. For the same reason there is none without a
current account (`setup-required`) or with a damaged setting.

**Making one.** One read transaction gives a consistent state while Cassetta runs, and the zip is streamed as it is read: no stop, no job lock, no
temporary file. A backup made during an import holds the listens stored so far.

- `GET /api/backup` for the admin, one at a time. An open read transaction holds back WAL checkpoints, so a download without progress for 60 s, or
  one that takes over an hour, is cut off. The client is left with a truncated zip, which a restore refuses.
- `cassetta backup` writes the same to standard output, with the same limits. It opens the database read-only: it migrates, seeds and writes
  nothing and takes no job lock. It refuses a database whose schema isn't exactly its own, older or newer, and a terminal as its output.

**Restoring** (`POST /api/restore`) replaces everything, so it needs the admin, the CSRF header and `confirmReplace=true`, which the web app sends
once the admin has typed "replace"; without it the request is refused before its body is read. Another ListenBrainz user's backup also needs
`confirmUsernameMismatch=true` (ADR-0016). An installation without an account has nothing to replace and needs neither: the setup page offers a
restore, to the signed-in admin only.

1. The upload is received and checked as an import's (ADR-0018), under the same guard: one upload at a time. The manifest is read, the free disk space
   checked, and the job lock waited for up to 20 s.
2. In the background a fresh database with this version's schema is filled from the backup, and the names, the covers, the statistics and every invariant of
   `cassetta check` are computed on it. The live database isn't touched, and pages keep showing it.
3. The swap copies the fresh database over the live one in one transaction (ADR-0003). It keeps the sessions (ADR-0015), sets `db_generation` above
   the live one's and stores the outcome (`last_restore`). A failure, a shutdown or a crash before its commit leaves the old data as it was.

**The safety copy.** Right before the swap the live database is copied to `/data/before-restore.db`, so a mistaken restore can be undone by
putting it back. Only the newest is kept. A new copy waits beside the previous one, as `before-restore.db.new`, and takes its place once the swap has
committed, so a restore that fails keeps the previous copy. After a crash in between, the next start puts a complete new copy in place, since it can't
tell whether the swap committed. The copy holds what the database held, sessions included.
None is made when there is no account. Its name doesn't start with `cassetta.db`, because the documented rollback moves `/data/cassetta.db*`.

**Disk space.** At its peak a restore needs about four times the database's size, three times on top of the live database: the fresh database, the safety
copy, and the write-ahead log, which holds the whole new database until it is checkpointed. The log gives that space back after the swap, also a failed
one, or with a later checkpoint when a reader holds it up (ADR-0003). When there is too little, the restore is refused
(`not-enough-space`) before anything is changed. The size of the fresh database is estimated from the backup, on the safe side, so a restore asks for
up to about four times the database's size to be free (measured: 3.8 times asked for, 3.0 used, ADR-0013).

**No `cassetta restore`.** An older version doesn't start on a newer database (ADR-0029), but it starts on an empty volume, and its setup page restores.

## Amendment (2026-12-25): format version 2

M10 adds the setting `guest_rewind` (ADR-0034), so the format's version becomes 2. A backup of version 1 is converted: the setting is filled from the backup's
`guest_timeframes`, as an upgrade fills it. Nothing else changed. A version of Cassetta that knows only version 1 (0.3) refuses a backup of version 2 as
`backup-too-new`.

## Amendment (2026-12-27): format version 3

The setting `rewind_cards` (ADR-0033) joins the backup, so the format's version becomes 3. In a backup of version 1 or 2 every card is on, as after an upgrade. A card that this version
doesn't know is left out of the list, when a backup is made and when one is restored: a list from a later version must not make the backup fail.

Version 3 was released with v0.5.0, so the next change of the format makes version 4.

## Amendment (2026-12-29): still format version 3

`guest_timeframes` no longer opens calendar periods to guests (ADR-0014), and no table, setting or member joined the backup. So the version stays 3: 0.5 restores a backup of this version, and
the other way round.

**Calendar kinds in a backup are taken and kept,** though the settings API refuses them. A backup of version 1 has no `guest_rewind`, which is filled from them. The same goes for a backup
that `cassetta backup` of this version makes of a database 0.3 left: it is of version 3, but has no `guest_rewind` either.

## Amendment (2026-12-29): the password in the database

The admin's password hash is a setting since 0.7 (`admin_password_hash`, ADR-0015). It stays out of the backup: a backup gets passed around and kept in other places, and whoever has the hash can test
guesses against it. So the format's version stays 3, and a file that names the setting is refused like any other unknown one.

A restore keeps the live password. The swap carries the hash over with its fingerprint and the sessions. `before-restore.db` holds the hash of its time, as it holds the sessions; it is made with mode 0600.

## Amendment (2026-12-30): format version 4

The setting `themes` (ADR-0035), the admin's own themes and which theme is in use, joins the backup, so the format's version becomes 4. A backup of version 1, 2 or 3 has none: after its restore there are no
themes of one's own, and none is chosen, as after an upgrade. 0.6 and older refuse a backup of version 4 as `backup-too-new`.

A restore holds the setting to the rules of the settings API. One exception, as with the cards of Rewind: a built-in theme that this version doesn't know becomes "none chosen", when a backup is made and when
one is restored.

## Amendment (2026-12-31): still format version 4

The setting `keyboard_shortcuts` (ADR-0036), whether the admin's keyboard shortcuts are on, joins the backup. The format's version stays 4: no release has written it yet. A backup without the setting, of version 1, 2 or 3 or made
by a development build before this change, restores with the shortcuts on, as after an upgrade.
