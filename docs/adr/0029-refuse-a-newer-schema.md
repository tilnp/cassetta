# 0029. Refuse a database with a newer schema

- **Status:** Accepted; implemented 2026-12-23; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-the-way-back-with-a-backup)
  and [Amendment](#amendment-2026-12-25-from-04-back-to-03)) and 2026-12-27 ([Amendment](#amendment-2026-12-27-from-05-back-to-04)) and 2026-12-29
  ([Amendment](#amendment-2026-12-29-from-06-back-to-05), [Amendment](#amendment-2026-12-29-from-07-back-to-06)) and 2026-12-30 ([Amendment](#amendment-2026-12-30-themes-and-the-way-back-from-07))
- **Date:** 2026-12-20

## Context

Migrations are embedded in the binary and `serve` applies them at startup (ADR-0003). They only go forward. When an
image is rolled back after an upgrade, the older binary meets a database that a newer one migrated. Before
this decision it started anyway: `/readyz` answered 503 (ADR-0021), but `serve` still seeded settings, cleaned up,
synced and imported with SQL written for the older schema (iteration 1 review, area A1). That can fail halfway or store
rows the newer schema doesn't expect. `cassetta check` already refuses such a database.

## Decision

- **`serve` refuses to start** when the database's migration version is higher than the binary's latest. It checks
  right after opening the database, before it migrates, seeds settings, cleans up or listens, so it changes no data.
  It logs one error and exits 1.
- **The error names both schema versions**, the database's and the binary's, and says what to do: run a version of
  Cassetta that knows the database's schema, or restore a copy made before the upgrade. It names no path.
- **No override**: no flag and no environment variable starts `serve` anyway.
- **No down migrations as a way back.** Rolling back means going back to the data from before the upgrade:
  - until backups exist (M9), a copy of the database made before upgrading, with Cassetta stopped;
  - from M9 on, restoring a backup (ADR-0019) that was made before the upgrade.

## Consequences

- A rolled-back container doesn't start (and restarts in a loop under a restart policy) until the operator runs the
  newer version again or brings back the older data. The log says why.
- Listens stored since the copy or backup are missing after a rollback; the next sync or import brings them back.
- The upgrade documentation must say to copy the database first; M9's documents restore-from-backup as the rollback
  path.
- `/readyz` keeps comparing the versions (ADR-0021): a newer binary can still migrate the database under a running one.
- Tests: `serve` on a database one version ahead exits 1, its log line names both versions, and the
  settings and tables are unchanged; the same version and an older one still start.

## Amendment (2026-12-25): the way back with a backup

An older version doesn't start on the newer database, so its web page can't restore on it either. The way back (M9, ADR-0019): stop, move the database
aside, start the older version, which then has an empty volume, sign in, and restore the backup on the setup page. It works between versions that both know backups.
The version before M9 (0.2) can't restore a backup: the way back to the data from before the upgrade is the copy of the database file.

Going back needs neither when no migration happened since the older version: the schema is the same, so it starts on the current database and keeps the current
data. That is so from 0.3.0 to 0.2.0 (tested with the published 0.2.0 image, also after a restore).

## Amendment (2026-12-25): from 0.4 back to 0.3

0.4 (M10) adds no migration, only the setting `guest_rewind` (ADR-0034). So 0.3 starts on a database that 0.4 has used and keeps the current data. Tested with the
published 0.3.0 image on made-up listens: it becomes ready, imports new listens, reads and saves the guest access, makes a backup that restores, and its
`cassetta check` passes. It ignores `guest_rewind` and leaves it as it is, so 0.4 finds it again.

A backup is no way back from 0.4 to 0.3 unless 0.3 made it: 0.4 writes format version 2 (ADR-0019), which 0.3 refuses as `backup-too-new`, changing nothing.

## Amendment (2026-12-27): from 0.5 back to 0.4

0.5 adds no migration, only the setting `rewind_cards` (ADR-0033). So 0.4 starts on a database that 0.5 has used and keeps the current data. Tested in both directions
with the published 0.4.0 image and an image of the change, on made-up listens: 0.4.0 becomes ready, shows every card of Rewind again, to a guest within the guest access, saves the
guest access, imports new listens, and its `cassetta check` passes. It ignores `rewind_cards` and leaves it as it is, so 0.5 finds the same cards off again.

A backup is no way back from 0.5 to 0.4 unless 0.4 or older made it: 0.5 writes format version 3 (ADR-0019), which 0.4 refuses as `backup-too-new`, changing nothing. 0.5
restores a backup of 0.4 with every card on.

## Amendment (2026-12-29): from 0.6 back to 0.5

0.6 adds no migration and no setting; it only stops opening calendar periods to guests (ADR-0014). So 0.5 starts on a database that 0.6 has used and keeps the current data. Tested in both
directions with the published 0.5.0 image and an image of the change, on made-up listens: 0.5.0 becomes ready, imports new listens, restores backups made by 0.6, and its `cassetta check`
passes. What guests may open in Rewind stays the same throughout, also after an upgrade straight from the published 0.3.0.

**What guests get from 0.5's statistics API** depends on whether the guest access was saved on 0.6. Without a save, the calendar periods chosen on 0.5 are still stored, so it answers them again.
After a save, and on an installation that began with 0.6, they are off there.

**From 0.6 straight back to 0.4 or 0.3** (tried for the release, with the published 0.4.0 and 0.3.0 images): both start on the database, keep the listens, import new ones and pass
`cassetta check`, and both refuse a backup made by 0.6 as `backup-too-new`. What guests get of the statistics API depends on the save in the same way.

## Amendment (2026-12-29): from 0.7 back to 0.6

0.7 keeps the password in the database (ADR-0015), in a setting that 0.6 ignores and leaves as it is. 0.6 needs `CASSETTA_ADMIN_PASSWORD_HASH`, made with its own `hash-password`, or it doesn't start. Its first
start ends the sessions, since that hash isn't the one they belong to.

Back on 0.7, what counts depends on what happened on 0.6:

| On 0.6 | On 0.7 again |
|---|---|
| No restore | The password 0.7 had stored counts, not the one set for 0.6. The sessions end |
| A restore, the variable still set | The restore took the stored hash away with the old database. The variable's hash is taken over, as in an upgrade, and the sessions stay |
| A restore, the variable removed or changed since | 0.7 refuses to start until `cassetta set-password` |

Tested in both directions with the published 0.6.0 image and an image of the change, on made-up listens: each row of the table; 0.6.0 without the variable refuses to start, and with it keeps
the listens, imports new ones and restores a backup made by 0.7; `cassetta check` passes after every step, and no backup of either version holds the hash. An installation of 0.6.0 that goes to
0.7 and back with the same variable keeps one password and its sessions throughout.

## Amendment (2026-12-30): themes, and the way back from 0.7

The themes of 0.7 (ADR-0035) are a setting too, `themes`, and add no migration. So 0.6 still starts on a database that 0.7 has used; it ignores the setting and leaves it as it is, and each browser shows what was last
chosen on 0.6.

**A backup is no longer a way back from 0.7 to 0.6** unless 0.6 or older made it: 0.7 now writes format version 4 (ADR-0019), which 0.6 refuses as `backup-too-new`, changing nothing. The test of 2026-12-29, in which 0.6.0 restored a backup made
by 0.7, was before this change.

Tested in both directions with the published 0.6.0 image and an image of this change, on made-up listens: 0.6.0 refuses 0.7's backup and keeps its data; back on 0.7 the theme is still the chosen one, unless a backup was
restored on 0.6.0, after which none is chosen; 0.7 restores a backup made by 0.6.0. The password's rows of the table above hold as before.
