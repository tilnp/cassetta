# M3: persistence and ingest

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M3 Persistence + ingest (done, PR #4 merged 2026-12-07)

Re-checked against ADR-0002/0003/0006/0007/0008/0009/0012/0013/0014/0016/0017/0028 and schema.md on 2026-12-06.
Changes from the plan:

- **Order:** the entities come before the listen insert (a listen's `track_id` and `credit_id` are `NOT NULL`), and
  the invariant checks before the `IngestBatch` property test, which uses them.
- **Display-name ties** are broken deterministically: most plays, then the spelling heard first (lowest
  `listened_at`), then byte order. The plan's "a tie keeps the current name" depends on the ingest order, so a
  rebuild could name an entity differently (ADR-0028: incremental == rebuilt). A spelling of a track is its
  listens' `track_name`, of a release their `release_name`; an artist's spellings are its credited names, weighted
  by the plays of each credit, and, only for an artist credited nowhere (an album artist only), the first artist of
  its releases' `release_artist_name`. Names are recounted only for entities whose batch brought another spelling
  or that lost listens, so a batch costs no full scan.
- **`listened_at` bounds:** besides a fractional value, one that is absent, not a number or outside [0, 9999-12-31)
  is rejected and counted (`invalid_listened_at`): the M2 re-review left the bound to the input boundary, and `IngestBatch` is the
  boundary that import and sync share; SQLite's date functions (ADR-0014) end at year 9999. ADR-0006 amended.
- **Missing pieces added:** accounts (create, for M4's setup), settings seeded at startup (timezone from
  `CASSETTA_TIMEZONE`, `key_version`, `db_generation`, separators, never-split list), the raw listen type and its
  validation (`domain/listen`), the job lock package (`internal/joblock`), the `staging_listens` columns (schema.md).
- **Artist MBIDs** come from the credited artists (`credit_artists.mbid`), so they can be re-derived from the
  credits; the album artist's MBID only decides `is_compilation`. `entity_mbids.is_primary` stays 0 until cover art
  needs it (M12).
- Re-resolution in M3 is the sync duplicate with a changed mapping. The submitted columns decide the track and
  release keys, so a re-map changes the credit (and the MBIDs and the compilation flag), never the track or release;
  the cleanup and refresh functions still handle any change, for M6 and M11.

Slices:

- [x] Migration `00001_init.sql`: every iteration-1 table and index of [schema.md](../schema.md); `staging_listens` gets
      the submitted and LB mapping columns and `UNIQUE(run_id, listened_at, recording_msid)`. Test
      `TestInitSchema`: after `Migrate` the schema holds exactly the planned tables and indexes, `foreign_key_check`
      and `integrity_check` pass, the readiness check reports current. Done: green
- [x] Constraints. Tests: `TestOneCurrentAccount` (a second current account is refused, two dormant ones are fine);
      `TestRestrictFKs` (deleting an artist, track, release or credit still referenced fails); `TestCascadeOwnedRows`
      (deleting an account removes its listens, sync runs, their staging listens and its import jobs, nothing else;
      deleting an entity removes its keys, a credit its `credit_artists`). Done: green
- [x] `sqlc` v1.31.1 pinned in `tools/go.mod`; `sqlc.yaml`, `internal/persistence/sqlite/queries/`, generated
      package `internal/persistence/sqlite/sqlcgen`; `make gen` regenerates; `make check` runs `sqlc-check` (`sqlc
      diff`). Test `TestSQLCCheckFailsWhenStale` (a temp copy: unchanged → passes; a changed query → fails). Done:
      green
- [x] Settings store: `Setting`/`SetSetting` (JSON values), `SeedSettings` (insert-if-absent: timezone from
      `CASSETTA_TIMEZONE`, `key_version` = `keys.Version`, `db_generation` 0, separators, never-split list), called
      by `serve` at startup. Tests: a second seed keeps the admin's value; a missing key → `errs.ErrNotFound`;
      invalid JSON refused. Done: green
- [x] `db_generation` (ADR-0013): `Store.Write(ctx, fn)` runs one write transaction; `tx.StatsChanged()` makes the
      commit bump the generation once. Tests: two marks bump once; `SetSetting("theme", …)` doesn't bump; a
      rolled-back write doesn't; another connection reads the new value. (Session writes join in M4, with the same
      test.) Done: green
- [x] Global job lock (ADR-0017), `internal/joblock`: exclusive non-blocking `flock` on `<data dir>/cassetta.lock`,
      `errs.ErrBusy` when taken. Race test (`-race`): 32 goroutines and a helper process try at once, exactly one
      holds it; after the holder process is killed the lock is free. Done: green
- [x] Accounts: `CreateAccount(username, current)`, `CurrentAccount`. Tests: a duplicate username →
      `errs.ErrConflict`; no current account → `errs.ErrNotFound`. Done: green
- [x] `domain/listen`: `Raw` (submitted and LB mapping columns), `Origin` (`api`, `export`), `Validate` → the
      integral `listened_at` or a rejection reason (`missing_msid`, `fractional_listened_at`,
      `invalid_listened_at`, `blank_artist_name`, `blank_track_name`). Tests `TestValidateListenedAt` (`N`, `N.0`,
      `N.5`, `1.6e9`, `-1`, year 10000, an empty number, a huge exponent), `TestValidateIdentity` (blank and
      whitespace names), `FuzzListenedAt` (a `big.Rat` oracle). ADR-0006 amended. Done: green
- [x] Artists by key (`artist_keys`): find or create. Tests: two spellings of one fold → one artist named by the
      first; a key that points at another artist (as after a merge) resolves to it. Done: green
- [x] Credits by identity (ADR-0008): find or create with `credit_artists` (positions from 0, MBIDs), primary artist,
      display name, `mb_match`. Two folds mapping to one artist (after a merge) keep one row, positions renumbered.
      Tests: the same lists parsed from two JSON spellings reuse one credit; the merged pair; `mb_match` stored.
      Done: green
- [x] Tracks and releases by (scope artist, key) (ADR-0009): find or create; a release's `artist_id` is its album
      artist; `is_compilation` set when a listen resolves its album artist to Various Artists. Tests: a song on two
      releases is one track; no release name → no release; Various Artists by name and by MBID. Done: green
- [x] `entity_mbids` at ingest (insert-if-absent): artist from the credited artists' MBIDs, recording from
      `recording_mbid`, release group from `release_group_mbid`. Tests: no MBID → no row; re-ingest adds none. Done:
      green
- [x] `IngestBatch(account, origin, listens)` in `services/ingest`, one write transaction: validate, resolve, find or
      create entities, insert with `local_ts` = `LocalTS(listened_at, settings timezone)`; result: inserted,
      updated, duplicates, rejected per reason (logged as counts only). Tests: a listen is stored with its columns;
      `local_ts` matches; each rejection reason counted, nothing written for it; the API and export copies of a
      listen dedupe on `(account_id, listened_at, recording_msid)`; another account's copy is a second listen;
      stats-changing batches bump `db_generation` once, a no-op batch not at all; a stored `key_version` other than
      `keys.Version` refuses the batch (`ErrKeyVersion`, ADR-0028). Done: green
- [x] Origin rules (ADR-0006, ADR-0017). Tests: an import duplicate whose mapping differs changes nothing (the stored
      row is byte-identical); a sync duplicate with a changed mapping updates the mapping columns and re-resolves
      (new credit, MBIDs); an identical sync copy is a no-op; the submitted columns never change. Done: green
- [x] `RecomputeExcluded(listenIDs)` (ADR-0012): bit 2 from the visibility of the listen's track, release and credit
      artists, bit 1 kept; `IngestBatch` calls it for inserted and re-resolved listens. Test: bit 2 matches
      visibility after ingest (an excluded track, release and credited artist each). Done: green
- [x] Display names (rule above), never for a locked name. Tests: 3 vs 2 plays → the 3; a tie → the spelling heard
      first, in either ingest order; a locked name never changes; an album-artist-only artist; a recount after the
      winning spelling's listens are gone gives the name back. Done: green. Re-resolution moves no spelling: MB data
      never keys an entity, so a re-mapped listen keeps its artists, track and release. Whatever deletes listens
      later (full-sync swap, account delete) recounts the names of their entities with `refreshNames`.
- [x] `is_compilation` is release-level (M2 re-review): set while any listen of the release resolves its album artist
      to Various Artists; recomputed for releases whose listens were re-resolved. Tests: either ingest order; a
      re-map that drops the MBID clears it unless another listen keeps it; a broken stored list fails the batch.
      Done: green. Whatever deletes listens later recomputes it for their releases too.
- [x] Orphan cleanup (ADR-0016, ADR-0017), one function scoped to candidate entities, plus the MBID refresh of the
      touched entities; `IngestBatch` runs both after re-resolution. Tests: an entity still used by any account's
      listen stays; an orphaned track, release, credit or artist is removed with its keys and MBIDs; an artist that
      only scopes a key stays; an MBID no listen carries any more is removed. Done: green (`Tx.CleanUp(touched)`)
- [x] `AfterBulkWrite(kind)` (ADR-0003): `ANALYZE` for import, full/range-sync swap, restore, rebuild and timezone
      rebuild; `PRAGMA optimize` for incremental sync and Apply. Test: per kind, the right statement runs once; an
      unknown kind is an error. Done: green
- [x] Timezone rebuild (ADR-0014) in `services/timezone`: takes the job lock, rewrites every `local_ts` with
      `LocalTS` and the `timezone` setting in one transaction with a `db_generation` bump, then
      `AfterBulkWrite(timezone)`. Tests: every `local_ts` equals `LocalTS` afterwards; with the lock held →
      `ErrBusy`, nothing changed; while it runs, a job lock attempt gets `ErrBusy`; a failure leaves the old values
      and zone; an invalid zone (`""`, `Local`, unknown, a path) → a validation error on `/timezone`; a failed
      `ANALYZE` after the commit is logged, not returned. Done: green
- [x] Invariants ([schema.md](../schema.md#invariants-cassetta-check-from-m3)) in `services/check`, and `cassetta
      check` (exit 0 clean, 1 violations or the check couldn't run, 2 usage; ids only, never names). Tests: a clean
      ingested database reports nothing; one broken fixture per invariant is reported; the command refuses a
      database whose migrations aren't current and never creates one. Done: green
- [x] `IngestBatch` property test (`testing/quick`): random batches (duplicates, both origins, re-maps, shuffled
      order) leave no invariant violation; re-ingesting the stored listens changes no row (ids and `db_generation`
      included); replaying the original batches changes no catalog row (their stale sync copies re-map listens back
      and forth, so a credit can return under another id); the catalog equals one rebuilt from the stored listens in
      another order and other batches (ADR-0028, compared by natural refs). Mutations (no name recount, no cleanup)
      fail it. Done: green
- [x] `internal/synth`: seeded synthetic listens shaped like the M0 benchmark (Zipf popularity, 30 % multi-artist
      credits, releases and MBIDs). Test: the same seed gives the same output, another seed another; the shape
      (valid, strictly increasing `listened_at`, recent years denser, skewed popularity, canonical MBIDs). Done: green
- [x] Ingest throughput benchmark (`make bench`, build tag `bench`): 1M `internal/synth` listens through
      `IngestBatch` in batches of 1,000 with the covering indexes, **≥ 10,000 listens/s** (M0 measured 32.7k/s with
      the narrower indexes); below that → stop and ask (ADR-0013 amendment item 6). Done: 15,481 listens/s, recorded
      in ADR-0013 with ANALYZE, a re-map batch, orphan deletes, the timezone rebuild and `cassetta check` at 1M
- [x] Docs: architecture.md (status, packages), schema.md (it explains migration `00001`), README (`cassetta check`,
      `make bench`, `make gen`). Done: `make check` green

### Review (2026-12-06)

Branch review (`/code-review`, high) before the PR: 6 findings (2 important, 4 nits), each verified (a failing test,
or for the docs the text itself) and fixed in its own slice:

- [x] A write transaction keeps memory bounded: every call of a package-level prepared statement went through
      `tx.StmtContext`, which keeps a copy until the commit (25 MB per 100k rewritten `local_ts`). sqlc no longer
      emits prepared queries; a transaction prepares each query text once (`txStmts`). Test
      `TestRebuildLocalTSBoundedMemory`; `make bench` 16.2k listens/s. This also removes the never-closed statement
      set of the throwaway store `openDB` seeds through (finding 5)
- [x] `duration_ms` outside (0, 24 h] and `inserted_at` outside `listened_at`'s range are stored as NULL (unknown),
      so no sum of listening time overflows or goes negative (`listen.DurationMS`, `listen.InsertedAt`). Test
      `TestIngestBoundsOptionalNumbers`
- [x] A re-resolution that moves a listen to another track, release or credit (a re-map alone doesn't, but the credit
      rules can change between insert and re-map) recounts the old track's, release's and album artist's names, the
      old release's compilation flag, and the old credit's artists whose spelling the new credit doesn't carry. Test
      `TestReresolveMovedListen`
- [x] `cassetta check` reports a missing timezone setting as a broken invariant (`timezone_setting`) with the others,
      instead of failing. Test `TestRunMissingTimezoneSetting`
- [x] The ADR-0006 digest row (CLAUDE.md) names the `listened_at` bounds of its amendment

`/security-review` on the branch diff: no finding (every query is static sqlc SQL with bound parameters; the job lock
and `cassetta check` paths come from the trusted data directory; logs and `cassetta check` output carry counts,
invariant names and ids only).

Full-area review (`bug-reviewer`, fresh contexts), pass 1. Areas: A store core (migration, transactions, settings,
accounts, cleanup, check queries, bulk), B store catalog/listens/names, C ingest service (+ `listen`, settings seed),
D timezone, check service, CLI, job lock, synth, bench. Every manifest complete. No critical or major finding; 7
minor at confidence ≥ 50, each verified with a failing test and fixed in its own slice:

- [x] `listened_at`: a literal with more digits than the exponent clamp (≥ 2^20) no longer brings a huge or tiny
      value back into range (`"1" + 2^20+1 zeros + "e-2000000"` was valid 10). The exponent saturates at 2^59,
      beyond any literal's digit count. Test `TestValidateListenedAt`
- [x] A release artist or release name made only of format characters (U+200B, U+2060) is blank: the album artist
      falls back to the primary artist, no release (it created an artist and a release with key `""`).
      `resolve.Blank` (the identity fold is empty) decides it in resolution and in the album artist's spellings.
      Tests `TestAlbumArtist`, `TestNoReleaseName`, `TestAlbumArtistNamesSkipBlank`, `TestFormatOnlyReleaseFields`
- [x] A timezone setting names an IANA zone: no `""`, `localtime`, `posixrules`, `posix/…`, `right/…` or
      non-canonical paths (`Europe/./Berlin`), which resolve through the host's zoneinfo or to UTC; one check for
      the setting service, ingest, `cassetta check` and `CASSETTA_TIMEZONE` (`domain/time.LoadZone`: canonical
      parts, each an ASCII capital then `[A-Za-z0-9._+-]`, as all 598 names of Go's tz database are). Tests
      `TestLoadZone`, `TestLoadZoneAcceptsTZData`, `TestSetRefusesAnInvalidZone`, `TestIngestRefusesBadArguments`,
      `TestRunBadTimezoneSetting`, `TestMoreInvalidValues`
- [x] `cassetta check` lists a row with several broken foreign keys once (`DISTINCT`: `foreign_key_check` returns a
      row per broken key); a table without rowids (key tables, `credit_artists`) is reported with no ids instead of
      a 0 per row. Test `TestViolations`
- [x] `synth` terminates with one artist (a multi-artist credit looped forever): the credit's size is drawn once,
      at most the number of artists. Test `TestSmallCatalogs`
- [x] `cassetta check` on a database newer than the binary says so, instead of advising `serve` to migrate it
      (goose has nothing to apply there). Test `TestCheckRefusesANewerDatabase`
- [x] The read pool sees the statistics of every ANALYZE, not only the first (SQLite loads them with the schema,
      and a repeated ANALYZE doesn't change the schema cookie): `AfterBulkWrite` runs its statement in a
      transaction that also creates and drops a view, so every connection reloads the schema and its statistics.
      Test `TestAfterBulkWriteReachesTheReadPool` (a pinned reader's plan follows the writer's after a second
      ANALYZE)

Pass 1, dropped below confidence 50: `CleanUp` counts a delete of an id that doesn't exist (45: no caller reports
the counts yet; M6 and M9 will); the check and `RebuildLocalTS` cursors start after id 0 (30: ingest never writes
an id ≤ 0; M9's restore must validate ids); artist cleanup scans the unindexed `artist_id` columns per candidate
(25: a re-map leaves few candidates; M9's account delete should reconsider); `CreateArtist`/`CreateCredit`/… keep
their first row when a later insert fails and the caller commits anyway (25: every caller rolls back on error); a
credit-rules change without the rebuild ADR-0008/0028 require can leave an orphan artist (35: rules change only
with a rebuild, M11); a `listened_at` in [0, 43199] west of UTC gives a negative `local_ts` (30: noted on M7, whose
period math must floor); a non-integer value stored in an INTEGER column (no STRICT tables) is quoted by the Scan
error `cassetta check` prints (35: only a hand-edited database); a failed job-lock release after the timezone
commit is returned as an error (30).

Pass 2 (fresh `bug-reviewer`s on the changed areas): "listen validation, release resolution, ingest names" and
"store maintenance and invariant checks": no finding at confidence ≥ 50 (dropped: invalid UTF-8 in a raw artist
list resolves differently from its stored canonical form, 20: every source decodes JSON, which replaces it; the
check cursors again, 30). "Timezone names, check CLI, synth": no critical or major; 1 minor at confidence 50,
verified with a failing test, and blocked on an owner decision; 2 dropped (`serve` writes the settings seed to a
database a newer version migrated, 30: `/readyz` answers 503, no ADR says serve must refuse; `cassetta check` opens
the writer pool, so it can't run on a read-only mount, 25):

- [x] **Resolved (owner decision 2026-12-07, see below):** zone rules came from the environment. `time.LoadLocation` prefers
      `$ZONEINFO` and the host's zoneinfo (the image's Debian tzdata) over the binary's embedded copy, and nothing
      records which tzdata computed `local_ts`. After a tzdata update that changes a zone's rules (Paraguay 2025,
      Egypt 2023, Kazakhstan 2024), stored listens keep the old offset, `cassetta check` reports them, and a
      rebuild gives other values. Verified: with `ZONEINFO` naming a zip whose `Europe/Ljubljana` holds Tokyo's
      rules, `LoadZone("Europe/Ljubljana")` puts a January listen at +9 h. See open question 18. Now the regression
      test `TestLoadZoneIgnoresHostZoneinfo`

### Owner decisions on questions 18 and 19 (2026-12-07)

- **18:** zone rules come only from the Go toolchain's tzdata, never `$ZONEINFO` or the system zoneinfo. The Go
  docs (`go doc time.LoadLocation`, go1.27.4) and source confirm the order `$ZONEINFO` → the system directories
  (`/usr/share/zoneinfo/`, …; distroless `static-debian13` ships them) → `$GOROOT/lib/time/zoneinfo.zip` →
  `time/tzdata` if imported, and `time/tzdata` exposes its data to no public API: the only public loader from bytes
  is `time.LoadLocationFromTZData`. So `domain/time` embeds a byte-identical copy of the toolchain's
  `lib/time/zoneinfo.zip` and loads every zone from it. A fingerprint of the configured zone's rules is stored with
  the Go and tzdata versions; at startup a different one rebuilds `local_ts` in one transaction under the job lock
  before `/readyz` reports ready (503 meanwhile), bumps `db_generation` and runs `ANALYZE`.
- **19:** yes, excluded listens count towards display names (as implemented); recorded in ADR-0012.

Slices (each: test first, then green):

- [x] Embedded tzdata: `internal/domain/time/zoneinfo.zip` is a copy of `$(go env GOROOT)/lib/time/zoneinfo.zip`
      and `TZDataVersion` the `DATA=` of its `update.bash` (`make gen` copies both); `LoadZone` reads the zone from it
      with `time.LoadLocationFromTZData`, never `time.LoadLocation`; `time/tzdata` is no longer imported. Tests:
      `TestEmbeddedTZDataIsTheToolchains` (bytes and version equal GOROOT's; fails, not skips, without them);
      `TestLoadZone`, `TestLoadZoneAcceptsTZData` (every zone of the embedded zip) unchanged; regression test
      `TestLoadZoneIgnoresHostZoneinfo` (a helper process with `ZONEINFO` naming a zip whose `Europe/Ljubljana` holds
      Tokyo's rules: `time.LoadLocation` there gives +9 h, so the setup bites, while `LoadZone` + `LocalTS` give
      +1 h; it failed before the fix with +9 h). Generator `internal/gen/tzdata` (`make tzdata`, tests). Done: green
- [x] Lint rule (`internal/archtest`): `time.LoadLocation` and the `time/tzdata` import only in `internal/domain/time`,
      tests included; the other tests load zones with `LoadZone`. Tests: the module passes; a fixture tree reports each
      use (plain, aliased, dot import, the import). Done: green (`TestModuleLoadsZonesOnlyInDomainTime`, six tests
      switched to `LoadZone`; the bug-reviewer and CLAUDE.md checklists name it)
- [x] `domain/time.Fingerprint(loc)` → `ZoneRules{Zone, Digest, TZData, Go}`: the digest is over the offsets this
      binary gives every `listened_at` in [0, `MaxListenedAt`) (Go's own `ZoneBounds` walk, equal offsets merged),
      so a Go or tzdata update that changes no offset changes no digest; `Same` compares zone and digest. Tests:
      deterministic; Tokyo's rules under Ljubljana's name differ; a change only in the TZif footer rule (the years
      after the table) differs; a link (`Europe/Ljubljana`, `Europe/Belgrade`) has the same digest but isn't `Same`;
      versions filled. Done: green
- [x] Setting `timezone_rules` (JSON `ZoneRules`): `timezone.Set` stores it in the rebuild transaction. Tests: after
      `Set` it is `Fingerprint` of the new zone; a failed `Set` keeps the old one (`TestSetStoresTheRules`; the busy,
      failure and invalid-zone tests compare the rules too). Done: green
- [x] `timezone.EnsureRules(ctx)`: under the job lock, when `timezone_rules` is absent or not `Same` as the binary's
      for the stored zone, rebuilds every `local_ts`, stores the rules and bumps `db_generation` in one transaction,
      then `AfterBulkWrite(timezone)`; otherwise writes nothing. Tests: current rules → no write, no bump, no
      ANALYZE; stale rules (listens written with other rules) → every `local_ts` equals `LocalTS`, one bump, rules
      stored, ANALYZE once; absent → rebuild; lock held → `ErrBusy`, nothing changed; a failing write → old values
      and rules; an invalid stored zone → an error. Done: green
- [x] `health.Service.Hold()`: readiness is false (and the reason logged) while a hold is open. Tests: held → not
      ready; released (twice is harmless) → ready. Done: green (`TestHold`)
- [x] `serve`: after migrate and seed, `EnsureRules` runs in the background with the job lock, retried with a capped
      backoff until it succeeds or shutdown; `/readyz` answers 503 until then; shutdown waits for it. Tests: a data
      directory with stale rules and the job lock held → `/readyz` 503; lock released → 200 and every `local_ts`
      rebuilt; SIGTERM during the wait exits 0. Done: green (`TestServeRebuildsStaleRulesBeforeReady`,
      `TestServeStopsWhileTheRebuildWaits`, `TestEnsureRulesAtStartup*`, `TestStartupBackoff`: 1 s doubling to a
      minute). A fresh database stores its rules at the first start, so `/readyz` is 503 for those milliseconds; the
      readiness tests poll, as Playwright's `webServer` already does)
- [x] `cassetta check`: invariant `timezone_rules` (stored rules `Same` as the binary's for the stored zone). Tests:
      a fresh ingested database is clean; absent or stale rules are reported. Done: green (`TestRunTimezoneRules`:
      missing, another digest, another zone, not JSON; other releases alone are clean; `TestCheckReportsStaleRules`:
      the report says a start of `serve` repairs it; the test databases store their rules as a start does)
- [x] Docs: ADR-0014 amended (tzdata source, fingerprint, startup rebuild), ADR-0012 (question 19), the digest in
      CLAUDE.md, schema.md (`timezone_rules`, the invariant), architecture.md if it names zone loading; the review
      item above ticked; open questions 18 and 19 settled. Done: `make check` green. Also ADR-0021 (a startup job
      holds readiness), README (`make gen`/`make tzdata`, the startup rebuild, `CASSETTA_TIMEZONE`)

### Review of the question 18 change (2026-12-07)

`/code-review` (high) on `4b3bb3d..HEAD`: 5 findings, and fresh `bug-reviewer` re-review passes on the two changed
areas: A, zone loading and the fingerprint (4 minor findings); B, the startup rebuild, readiness and the check (5
minor). Every manifest is complete, with no critical or major finding.

- [x] A 27 MB build output (`./cassetta`, from `go build ./cmd/...` at the root) was committed with the startup
      rebuild (`feat(serve): rebuild local_ts …`) and pushed, then untracked; `/cassetta` is gitignored. On the
      owner's instruction the branch was rewritten without it: see "Owner decision: clean the branch history".
- [x] The first `feat(check): report zone rules …` commit was pushed red: the ingest property test failed until a
      second commit of the same name gave its fixture the zone rules. The rewrite squashed the two (now fe62e9b).
- [x] `TestEnsureRulesAtStartupStops` passed for the wrong reason (it cancelled before the wait began). It now
      cancels once the wait has begun, and fails when the wait ignores cancellation (checked with that mutation).
- [x] The rules walk missed Go's load-time cache when a footer rule starts daylight time in the previous UTC year
      (A, 55; the embedded zones have no such rule). The walk now stops at the cached span's bounds. Test: zone
      `Test/NewYear` in `TestTransitionsMatchLocalTS`, failing before the fix
- [x] The generator could pair a new zip with the old version (A, 60). It now writes both to temporary files, then
      renames them, putting the old zip back if the second rename fails. Test `TestRunWritesBothOrNeither`
- [x] An invalid stored zone was retried forever with only a warning (code review, important; B, 30). Retrying stays,
      because it heals once the zone is set without a restart, but each attempt logs an error naming the repair.
      `cassetta check` names it too, and ADR-0014 and M4's timezone slice record that the setting must be writable
      while the server isn't ready. Tests `TestEnsureRulesAtStartupInvalidZone`, `TestCheckReportsBadTimezone`
- [x] The lint rule also forbids `time.LoadLocationFromTZData` and `time.Local` outside `domain/time` (code review
      nit; A, 35). `make tzdata` is phony (A, 25)
- Dropped: an unsorted TZif transition table can make the walk skip an offset (A, 55, not reproducible through
  `LoadZone`: the tz database's tables are sorted, and Go's own lookup assumes it; now documented as the walk's
  precondition). `make tzdata` with a local Go newer than go.mod's toolchain copies that Go's tzdata (code review
  nit: the test fails loudly rather than silently, and the repository builds with go.mod's toolchain). ANALYZE
  is lost when shutdown cancels it right after a startup rebuild (B, 25: the stats stay correct, and the next bulk
  write refreshes the statistics).

`make docker-test` green (healthy on an empty `/data`).

### Owner decision: clean the branch history (2026-12-07)

The owner allowed rewriting this unmerged branch, an exception to "never rewrite pushed history", which keeps
holding for `main`. Confirmed in the same decision: `/readyz` 503 at the first start and the retry of an invalid
stored zone.

- [x] Rewrite `main..HEAD`: the build output `cassetta` removed from every commit (`git filter-branch
      --index-filter`), the commit that only untracked it dropped as empty, and the red `feat(check)` commit squashed
      into its fix (fe62e9b). Done: `git log main..HEAD --stat` names no `cassetta`, `git diff` of the old head
      154cd21 against the new head 1a3400c is empty, 57 commits (59 before), the Go suite with `-race` green at
      fe62e9b, force-pushed with `--force-with-lease` (pre-push `make check` green)
- [x] Pre-commit: a staged file over 1 MiB or with a NUL byte (binary) is rejected, naming the path and the rule; a
      deletion is never rejected, so a stray file can always be untracked. Allowlist (binary only, the size limit
      has none): `internal/domain/time/zoneinfo.zip`, the tzdata copy ADR-0014 embeds and `make tzdata` replaces.
      Test `TestPreCommitRejectsLargeOrBinaryFiles`: small text passes; exactly 1 MiB passes; 1 MiB + 1 byte, a
      NUL byte, and a name with spaces are rejected; the staged blob counts, not the working tree; the allowlisted
      zip passes, the same zip elsewhere doesn't; a renamed binary is rejected; `git rm --cached` of a committed
      binary passes, alone or with a text file. Done: green (ADR-0026, README and CLAUDE.md name the rule)
- [x] Makefile: every `go build` writes into `bin/` (`-o bin/…`); `make go-build` compiles every Go package, its
      executables into `bin/`; `/cassetta` stays in `.gitignore`. Test `TestMakefileGoBuildsWriteToBin`: every
      `go build` recipe line of the Makefile has `-o bin/`, and so has every one `make -n go-build build e2e-bin`
      prints; git ignores `cassetta` and `bin/cassetta`. Done: green (fails with `-o` or the ignore line removed;
      README and CLAUDE.md list `make go-build`)
- [x] ADR-0026 amended and the CLAUDE.md rule and digest: `main` is never rewritten; an unmerged feature branch may
      be rewritten only on the owner's explicit instruction. Done: `make check` green
- [x] Handoff below; the confirmed decisions marked in the handoff of question 18. Done: `make check` green, pushed

### Handoff (M3, 2026-12-07, branch history)

- **Done:** the owner's decision above. History rewritten: no commit holds the build output `cassetta`, the red
  `feat(check)` commit is squashed into its fix (fe62e9b), the tree is unchanged (old head 154cd21, new 1a3400c),
  force-pushed with a lease. The pre-commit hook rejects staged files over 1 MiB or binary (allowlist:
  `internal/domain/time/zoneinfo.zip`, binary only), `make go-build` compiles into `bin/`, and ADR-0026 and
  CLAUDE.md allow a feature-branch rewrite only on the owner's explicit instruction. `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4, ready for review (its description updated for the rewrite).
- **For the owner:** the binary allowlist isn't empty as expected: `zoneinfo.zip` is the tz database ADR-0014
  embeds, and `make tzdata` replaces it after a toolchain update, so without the entry that commit would be
  rejected. Old clones and the PR's earlier pushes still hold the old commits until GitHub and local reflogs
  expire them; `main` never received them.
- **Next:** the owner reviews and merges PR #4; M4 in a new session.

### Handoff (M3, 2026-12-07, question 18 resolved)

- **Done:** owner decisions 18 and 19. Zones load only from an embedded byte-identical copy of the Go toolchain's
  tzdata (`make tzdata`, a test against GOROOT, a lint rule). A rules fingerprint is stored in `timezone_rules`:
  a digest of the offsets this binary gives every `listened_at`, with the Go and tzdata releases. At startup a
  different fingerprint rebuilds `local_ts` under the job lock before `/readyz` is ready. `cassetta check` reports
  stale rules. The ZONEINFO reproduction is the regression test `TestLoadZoneIgnoresHostZoneinfo`. Amended:
  ADR-0014, ADR-0012 (question 19), ADR-0021; also schema.md, architecture.md, README and the digest. Reviews
  above. `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4, ready for review.
- **Owner decided (2026-12-07):** the branch was rewritten without the 27 MB binary; see the handoff above.
- **Decisions taken for the owner to confirm:** the fingerprint compares zone and digest only, so a release
  change that moves no offset needs no rebuild. The digest walks Go's own zone bounds over [0, 9999-12-31), so a
  Go change in how the rules are read also counts. A fresh database stores its rules at the first start: `/readyz`
  is 503 for those milliseconds (**confirmed by the owner, 2026-12-07**). Startup retries back off 1 s, doubling, up
  to a minute, and an invalid stored zone is retried too, logged as an error (**confirmed, 2026-12-07**).
  `cassetta check` treats missing rules as broken.
- **Next:** the owner reviews and merges PR #4; M4 in a new session.

### Handoff (M3, 2026-12-07)

- **Done:** every M3 slice: migration `00001` (the iteration-1 schema), settings and their seed, `db_generation`,
  the job lock, accounts, find-or-create of artists, credits, tracks and releases by key, `IngestBatch` (validate,
  dedupe, resolve, store; a sync copy with a new mapping re-resolves), the excluded bit, display names,
  compilations, orphan cleanup, statistics after bulk writes, the timezone rebuild, `cassetta check`, the ingest
  property test, `internal/synth` and `make bench` (16.2k listens/s at 1M, floor 10k). Reviews: `/code-review`
  (5 fixes), `/security-review` (no finding), full-area `bug-reviewer` pass 1 (4 areas, 7 fixes) and pass 2 (3
  changed areas, no critical or major). `make check` green.
- **PR:** https://github.com/tilnp/cassetta/pull/4 (draft, `WIP:`, blocked on open question 18; resolved, see the
  next handoff above).
- **Blocker (resolved 2026-12-07):** open question 18, which tzdata decides `local_ts` and what a change of its rules triggers. The
  verified finding is in "Review (2026-12-06)". Once the owner answers: implement it as a slice (or, for "accept
  the drift", document it in ADR-0014 and schema.md), tick the item, `make check`, mark the PR ready.
- **Open, not blocking:** question 19 (excluded listens and display names).
- **Decisions taken in M3 for the owner to confirm in review:** the deterministic display-name tie-break (most
  plays, first heard, byte order); the `invalid_listened_at` reason (ADR-0006 amendment); only canonical MBIDs
  become entity attributes, and an artist's MBIDs come from its credits; ingest refuses a database of another key
  version (`ErrKeyVersion`); `duration_ms` outside (0, 24 h] and `inserted_at` outside `listened_at`'s range are
  stored as NULL; `cassetta check` exits 0 clean, 1 broken or not runnable, 2 usage, and refuses a database of
  other migrations; a failed ANALYZE after a committed timezone rebuild is logged, not returned; an artist that
  scopes a key counts as used; a write transaction prepares each query once (no package-level prepared
  statements); the re-ingest property is stated precisely (a stale re-map may give a credit a new id); timezone
  names must be canonical (`LoadZone`); a broken foreign key in a table without rowids is reported without ids;
  `AfterBulkWrite` changes the schema and back so the read pool reloads the statistics.
- **Next:** the owner answers question 18; a session resolves it on this branch and marks the PR ready. M4 after
  the merge.
