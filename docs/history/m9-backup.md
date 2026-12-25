# M9: backup export and restore

Archived from [docs/TODO.md](../TODO.md) on 2026-12-25, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M9 Backup export and restore

Issue: [#32](https://github.com/tilnp/cassetta/issues/32). Branch `feat/m9-backup`, one PR. Planned and approved on 2026-12-25; the
decisions are in [ADR-0019](../adr/0019-backup-format.md#amendment-2026-12-25-the-design-for-m9). If something doesn't match the plan, stop and
ask. If the branch passes 65 commits before group E, stop and propose A to D as part 1.

**Start**

- [x] 0a. These slices, checked against the ADRs and the schema.
- [x] 0b. ADR-0003, 0015, 0016, 0017, 0018, 0019, 0025, 0028 and 0029 amended, digest, `schema.md`. Test: `TestDocLinksResolve`.

**A. The swap** (`internal/persistence/sqlite`, `internal/diskspace`)

- [x] 1. `Store.Replace` copies a database over the live one with SQLite's online backup, 1,024 pages at a time. `TestReplace`: the pools see
      the new rows without reopening; a reader with an open snapshot still sees the old ones.
- [x] 2. All or nothing. `TestReplaceCanceled`; `TestReplaceKilled`: a child process killed mid-copy leaves the old data, and every invariant holds.
- [x] 3. `db_generation` grows past the live one, `covers_generation` follows. `TestReplaceGeneration`.
- [x] 4. Sessions and `admin_credential` are carried over. `TestReplaceKeepsSessions`; one signed out before the swap stays signed out.
- [x] 5. The safety copy, mode 0600. `TestSafetyCopy`: opens with the old data; replaces the previous one only when complete; none without an account.
- [x] 6. Free space. `TestReplaceNeedsSpace`: with too little, nothing is written and the live data stays; what a swap really writes, measured,
      is less than what the check asks for.

**B. The format** (`internal/safezip`, `internal/backupfile`)

- [x] 7. The generic zip checks move from `lbexport` to `safezip`; the tests and fuzz targets of `lbexport` stay as they are. `TestOpenSelects`.
- [x] 8. The writer: NDJSON, listens split at 512 MiB, `manifest.json` last. `TestWriter`, `TestWriterRefusesOverLimit` per limit.
- [x] 9. The reader: strict JSON, only known files and members. `TestReader`: checksum, count, missing or extra file, truncated, zip bomb,
      no manifest.
- [x] 10. Versions. `TestNewerFormatRefused`, also when the rest of the manifest is unknown.
- [x] 11. `FuzzReadBackup`: no panic, the limits hold.

**C. Making a backup** (`services/backup`, `openapi.yaml`, `internal/api`, `cmd/cassetta`)

- [x] 12. The store streams accounts, settings, runs and listens in one snapshot. `TestBackupSnapshot`: writes during the read don't show;
      memory doesn't grow with the listens.
- [x] 13. `backup.Write` with a list of the settings it takes. `TestBackupLeavesOut`: no session, art key, fingerprint or running sync; a new
      setting fails the test until it is listed or excluded.
- [x] 14. `GET /api/backup`. Tests: guest 401; HEAD starts none; a second one 409; file name, `no-store`; an error before the first byte is a
      problem, after it the connection aborts.
- [x] 15. `TestBackupStalledClient`: cut off, the snapshot ends and a checkpoint completes; `TestBackupAtShutdown`: ends at once.
- [x] 16. `sqlite.OpenReadOnly`. Tests: a write fails; paths with `%`, `?` and `#`; the file's bytes unchanged, server running or stopped.
- [x] 17. `cassetta backup`. Tests: an older or a newer schema exits 1 and says why; a terminal refused; a broken or stalled pipe exits 1; extra
      arguments exit 2.

**D. Restoring** (`services/uploads`, `services/backup`, `services/lbsync`, `internal/api`, `cmd/cassetta`)

- [x] 18. The upload guard, rate limit and receiving move from `importexport` to `services/uploads`; the import's tests stay. `TestOneUploadAtATime`
      across both.
- [x] 19. The fresh database, made by the store behind an interface. `TestFreshDatabase`: the current schema; discarded on a failure.
- [x] 20. Settings and accounts, by the rules of the settings API. `TestRestoreSettings`: unknown key, kind, zone, interval; two current accounts;
      an invalid username.
- [x] 21. Listens and sync runs. `TestRoundTrip`: every raw column byte for byte; an invalid listen or one given twice fails the restore.
- [x] 22. The end: recount, covers, a new art key, `ANALYZE`, the invariants. `TestRestoreEqualsIngest`.
- [x] 23. `Start` and the order of its refusals, one test each, no file left; `TestRestoreAnotherUser`: nothing of the old account is left.
- [x] 24. The job: progress, fixed error classes, `last_restore`. One test per class; a panic; no content in the log.
- [x] 25. Shutdown in each phase leaves the old data; the next start removes `restore-*` and keeps the safety copy.
- [x] 26. Sync reads the account again under the job lock. `TestSyncAfterARestore`, manual and scheduled.
- [x] 27. `POST` and `GET /api/restore`, the problems `backup-too-new` and `not-enough-space`. Tests: CSRF, guest 401, 413, 415. The `job-running`
      text names every holder of the lock ([#58](https://github.com/tilnp/cassetta/issues/58)).
- [x] 28. Wired in `serve`. `TestServeRestores`: the scheduler follows, the totals are warm, old cover addresses are 404; on an empty
      installation too.
- [x] 29. `TestBackupCommandWhileImporting`: beside a `serve` that imports, and the result restores.

**E. Web app**

- [x] 30. The upload helper serves both uploads; the import's tests stay.
- [x] 31. Download in Settings › Data. Tests: signed out meanwhile, unreachable, another download running.
- [x] 32. The restore dialog with the typed word. Tests: wrong word, each refusal, another user's backup.
- [x] 33. Progress and outcome. Tests: every view state, a reload meanwhile, each error class.
- [x] 34. After a restore every query is refreshed. Test: overview, settings and setup status.
- [x] 35. Setup page: "Restore a backup". Tests: a guest gets the sign-in; success leads to the overview.

**F. End to end**

- [x] 36. `backup.spec.ts`: download, change, restore; on the setup page; axe; three browsers.
- [x] 37. `make docker-test`: `cassetta backup` in the container writes a complete zip.
- [x] 38. `make bench`: backup and restore at 1M listens, heap, how long the swap holds the writer (under 30 s), peak disk use. The numbers go into
      ADR-0013 and `deploy.md`.

**G. Finish**

- [x] 39. Docs: usage, deploy, README, SECURITY, CHANGELOG, architecture, design, testing.
- [x] 40. Reviews (`/code-review`, `/security-review`, `bug-reviewer` per area), fixes, `make docker-test`, `make e2e-browsers`.
- [x] 41. The PR ([#137](https://github.com/tilnp/cassetta/pull/137)), its link here, the handoff on the issue.
