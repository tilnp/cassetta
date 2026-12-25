# 0003. SQLite with goose migrations and sqlc

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-replacing-the-database-and-reading-it-only))
- **Date:** 2026-12-04

## Context

One user's listening history is at most a few million rows. A database server would add operations work for no
gain; a single file under `/data` is easy to back up and move.

## Decision

- SQLite through `modernc.org/sqlite` (pure Go, so `CGO_ENABLED=0` and a static binary). M0 measured v1.64.0,
  which bundles SQLite 3.54.1.
- One file, `/data/cassetta.db`, in WAL mode. Writes go through a single writer (one connection or a mutex); reads
  use a pool.
- Every pooled connection sets its pragmas through the DSN: `foreign_keys(1)`, `busy_timeout`, `journal_mode(WAL)`.
  A test checks `PRAGMA foreign_keys` on every connection of the pool.
- Foreign keys: `ON DELETE CASCADE` only where the child is owned by its parent (listens, sync runs and import jobs
  by their account, staging listens by their sync run, match keys by their entity, credit artists by their credit,
  changes by their changeset). `RESTRICT` everywhere else (including `track_release_rules`, which edits maintain),
  so a missed reference fails loudly instead of deleting data.
- Schema changes are versioned `goose` migrations embedded in the binary. Never edit a released migration.
- Queries are written in SQL and compiled with `sqlc` into typed Go. Parameterized SQL only; dynamic SQL is limited
  to choosing among fixed fragments (e.g. a sort column from an enum).
- After bulk writes the store refreshes the planner's statistics, because the query planner's index choice depends
  on them (ADR-0013, amendment item 3): `ANALYZE` after every bulk operation (import, full/range-sync swap, restore,
  rebuild, timezone rebuild), `PRAGMA optimize` after an incremental sync and after Apply. One store function,
  called with the operation's kind, chooses. Every connection, the read pool included, then plans with the new
  statistics: SQLite loads them with the schema, so the same transaction changes the schema and changes it back
  (found in the M3 review: a repeated `ANALYZE` reached only the writer).

## Consequences

- No cgo, simple cross-builds, distroless static image.
- The pure-Go driver is about 2× slower than the cgo one on heavy aggregates (M0 spike, ADR-0013); the index design
  has to compensate.
- `sqlc diff` and a check that generated code is up to date join `make check` when queries exist (M3). `sqlc diff` doesn't
  see a generated file whose queries are gone, so `make sqlc-check` looks for one itself.

## Amendment (2026-12-25): replacing the database, and reading it only

For M9 (ADR-0019).

- **A restore's swap uses SQLite's online backup API**, from the fresh database into the live one, on the writer's connection. The copy is one write
  transaction of the live database: readers keep their snapshot and see the new data with their next transaction, no connection is reopened, no file
  renamed, and a crash before the commit leaves the old data.
- **The write-ahead log's file is cut back to 64 MiB** (`journal_size_limit`, set through the DSN) when SQLite starts it again from the beginning.
  Without it the file would keep the size of the largest transaction, which for a swap is the whole database.
- **`cassetta backup` opens the database read-only** (`mode=ro`). SQLite takes that only in a `file:` URI, so this one address is a URI, built with
  `net/url`, which escapes `%`, `?` and `#`. Everything else keeps opening a plain path.
