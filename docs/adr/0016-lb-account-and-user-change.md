# 0016. ListenBrainz account and user change

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

The admin sets the ListenBrainz username in the web UI and may change it later (a new LB account, or a mistake).
Listens belong to an LB user; catalog fixes (merges, renames, hides) are about music, not about one user.

## Decision

- The LB username lives **only** in `accounts(id, lb_username UNIQUE NOT NULL, created_at, is_current)`; a partial
  unique index `ON accounts(is_current) WHERE is_current = 1` allows at most one current account. "Exactly one after
  setup" is enforced by the service (there are none before setup).
- Every listen has an `account_id`. Stats, Rewind and search always cover the **current** account.
- One catalog (artists, releases, tracks, credits, keys and the edits to them) is shared by all accounts.
- Changing the username offers two paths, both confirmed:
  - **Keep:** the old account becomes dormant; its listens stay but don't show. Switching back to that username
    reactivates it.
  - **Delete:** a typed confirmation, and a backup export is offered first (ADR-0019). Then in one transaction: the
    account's listens and owned rows are deleted (explicit ordered deletes, not a cascade chain), then the entities
    (with their keys, credits, MBIDs, art and track release rules) no longer referenced by any remaining listen of any
    account, and the home pins and suggestion dismissals that point at them (these have no foreign key, so the cleanup
    deletes them explicitly). The cleanup is scoped to what this delete orphaned, so dormant accounts keep their
    catalog. The same cleanup function runs after sync re-resolution and full-sync swaps (ADR-0017). With no other
    account left this is a full data reset; settings and themes stay.
- Search only returns entities with at least one counted listen in the current account (ADR-0027), so a dormant
  account's catalog doesn't leak into the current one's search. The one exception is admin-only: the admin may opt
  to include zero-play entities (to find and fix catalog rows), which can show the admin a dormant account's
  catalog. Guests never get zero-play entities.

## Consequences

- Listen identity includes `account_id` (ADR-0006); two accounts can hold the same listen.
- The user-change flow depends on backup export (iteration 2, M9).
