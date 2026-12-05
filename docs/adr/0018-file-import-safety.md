# 0018. File import safety

- **Status:** Accepted; amended 2026-12-05 after the export scan (see [Amendment](#amendment-2026-12-05))
- **Date:** 2026-12-04

## Context

The ListenBrainz export import accepts a user-uploaded zip: the largest attack surface in the app (zip bombs, path
traversal, huge lines, wrong file types, memory exhaustion).

## Decision

- Upload: admin only, streamed to a temp file under `/data/tmp` through `http.MaxBytesReader` (default cap 1 GiB).
  Never buffered in memory.
- Type check by magic bytes (`PK\x03\x04`), not by name or Content-Type.
- The uploaded zip is the only file written: one temp file, deleted when the job ends (success or failure) and on
  startup if a crash left one behind. It is read in place with `archive/zip`, entry by entry, as bounded streams;
  **no entry is ever extracted to disk.**
  Limits: at most 10,000 entries; per-entry and total **uncompressed bytes are counted while reading** (default
  total cap 4 GiB), not trusted from headers; nested archives are not opened.
- Entry names are validated (no absolute paths, no `..`, no backslashes or NUL), and only the expected entries are
  read (`user.json`, `listens/**/*.jsonl`); everything else is ignored.
- JSONL is parsed line by line with a maximum line length (default 1 MiB) and strict decoding into a fixed struct;
  bad lines are counted and skipped, with a cap after which the import fails.
- The import runs as a job (`import_jobs`) with progress, batched writes through the normal ingest path (as an
  `export` batch, so a duplicate changes nothing, ADR-0006), and a final report: listens read, inserted, rejected by
  reason, and duplicates (read − inserted − rejected, not stored separately). The job takes the global job lock
  (ADR-0017); an upload while another job runs is refused with 409 before anything is written. It ends with
  `ANALYZE` (ADR-0003).
- Fuzz tests for the zip walker and JSONL reader; fixtures for a zip bomb, nested zip, `../` and absolute names, an
  oversized line, wrong magic, an oversize upload and a truncated archive; a streaming test asserts bounded memory
  with a large synthetic export.

## Consequences

- Limits are configurable but have safe defaults, checked against a real export (amendment below).

## Amendment (2026-12-05)

The M2 export scan of a real ListenBrainz export (65,848 listens, March 2023 to December 2026, 47 archive entries) (14.2 MB compressed) stays far below half of every default, so the defaults stand:
largest line 2,754 B (limit 1 MiB), 47 entries (limit 10,000), largest entry 5.4 MB and total 75.5 MB uncompressed
(limit 4 GiB).
