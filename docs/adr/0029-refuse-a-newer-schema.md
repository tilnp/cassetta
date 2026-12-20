# 0029. Refuse a database with a newer schema

- **Status:** Accepted (implemented in the fix phase of the iteration 1 review)
- **Date:** 2026-12-20

## Context

Migrations are embedded in the binary and `serve` applies them at startup (ADR-0003). They only go forward. When an
image is rolled back after an upgrade, the older binary meets a database that a newer one migrated. Today it starts
anyway: `/readyz` answers 503 (ADR-0021), but `serve` still seeds settings, cleans up, syncs and imports with SQL
written for the older schema (iteration 1 review, area A1). That can fail halfway or store rows the newer schema
doesn't expect. `cassetta check` already refuses such a database.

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
- Tests (fix phase): `serve` on a database one version ahead exits 1, its log line names both versions, and the
  settings and tables are unchanged; the same version and an older one still start.
