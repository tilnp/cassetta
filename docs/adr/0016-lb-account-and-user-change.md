# 0016. ListenBrainz account and user change

- **Status:** Accepted; the user change itself isn't built (amendments 2026-12-23 and
  [2026-12-29](#amendment-2026-12-29-planned-for-v100-and-a-third-case)); amended 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-restoring-another-users-backup))
- **Date:** 2026-12-04

## Context

The admin sets the ListenBrainz username in the web UI and may change it later (a new LB account, or a mistake).
Listens belong to an LB user; the catalog is about music, not about one user.

## Decision

- The LB username lives **only** in `accounts(id, lb_username UNIQUE NOT NULL, created_at, is_current)`; a partial
  unique index `ON accounts(is_current) WHERE is_current = 1` allows at most one current account. "Exactly one after
  setup" is enforced by the service (there are none before setup).
- Every listen has an `account_id`. Stats and Rewind always cover the **current** account.
- One catalog (artists, releases, tracks, credits and keys) is shared by all accounts.
- Changing the username offers two paths, both confirmed:
  - **Keep:** the old account becomes dormant; its listens stay but don't show. Switching back to that username
    reactivates it.
  - **Delete:** a typed confirmation, and a backup export is offered first (ADR-0019). Then in one transaction: the
    account's listens and owned rows are deleted (explicit ordered deletes, not a cascade chain), then the entities
    (with their keys, credits, MBIDs and covers) no longer referenced by any remaining listen of any
    account. The cleanup is scoped to what this delete orphaned, so dormant accounts keep their
    catalog. The same cleanup function runs after sync re-resolution and full-sync swaps (ADR-0017). With no other
    account left this is a full data reset; settings and themes stay.

## Consequences

- Listen identity includes `account_id` (ADR-0006); two accounts can hold the same listen.
- The user-change flow depends on backup export (iteration 2, M9).

## Amendment (2026-12-23): the user change is an idea, not planned

The owner took changing the username out of iteration 2. M9 keeps the backup only. Everything else in this record stays in
force: one current account, `account_id` on every listen, one shared catalog, and the orphan cleanup, which sync uses. The
two paths above stay the rules for the day it is planned, together with:

- An account that is dormant under the wanted name is reactivated. Setup's 409 for an existing name must not apply to it.
- Sync reads the account again under the job lock, as import does (`TestStartRechecksTheAccountUnderTheLock`).
- `GET /api/syncs/{id}` answers for a dormant account's run too; whether it should is decided then.
- Until then nothing makes an account dormant or changes the current one, so only tests reach the problem
  `account-changed` (ADR-0025). M9 checks whether restoring another user's backup during an upload can reach it.

## Amendment (2026-12-25): restoring another user's backup

Owner decision for M9 (ADR-0019).

- **Allowed on purpose:** restoring the backup of another ListenBrainz user than the current account's. It needs a second confirmation, and it replaces the
  account as part of replacing everything.
- **It is not the user change** that the amendment of 2026-12-23 took out of the plan. Nothing is kept: no dormant account, no listens of the old user, no
  switching back. (The safety copy is a file for undoing the restore, not an account.) The user change stays an idea, with its rules above.
- **`account-changed` is still reached by tests only.** An import and a restore share the upload guard, so no restore runs while an import's upload is
  received. A sync could have met another account: it read the account before it took the job lock. It now reads it again under the lock (ADR-0017).

## Amendment (2026-12-29): planned for v1.0.0, and a third case

The user change is planned for v1.0.0 ([#47](https://github.com/tilnp/cassetta/issues/47)), with the two paths above and the rules of the amendment of
2026-12-23. It also covers a third case: **the same ListenBrainz account gets a new name.** That isn't a change of the user, so nothing
becomes dormant and nothing is deleted: the current account keeps its row, and with it its listens, its sync runs and all settings. How Cassetta makes sure
that it is the same account is decided when it is planned in detail.
