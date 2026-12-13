# 0027. Search

- **Status:** Accepted (FTS5 trigram availability confirmed in M0); lands in iteration 3; amended 2026-12-13 (see
  [Amendment](#amendment-2026-12-13-admin-only))
- **Date:** 2026-12-04

## Context

Search should find artists, releases and tracks by any part of their name, including spellings that were merged
away. It is the admin's tool (see the amendment): guests never search.

## Decision

- An FTS5 virtual table `search_fts(text, kind UNINDEXED, entity_id UNINDEXED, tokenize='trigram')` over
  SearchFolded (ADR-0010) entity names and **all match keys**, so merged-away spellings still find their target.
  Kept in sync by triggers on every write path.
- **FTS yields candidate ids only.** The search service then joins the entity tables and filters **on the server,
  before ranking or paging**:
  - only entities with at least one counted listen in the current account (`EXISTS` on the listens indexes; for
    artists through `credit_artists(artist_id, credit_id)`); the admin may opt to include zero-play entities
    (ADR-0016);
  - hidden entities are found too: the visibility filter was the guests' path, removed below (an excluded entity
    has no counted listen, so it shows only with the zero-play option).
- **Admin only.** The search operations keep the spec's default security (admin, ADR-0015): a guest's request is
  401 from the gate before anything is read, and the service checks the role again. There is no setting that opens
  search to guests.
- Queries shorter than 3 characters (below the trigram length) use a prefix range scan instead of FTS, on
  `search_keys(fold, kind, entity_id)`: the same SearchFolded names and match keys as `search_fts`, in a plain table
  with an index on `fold`, created by the iteration-3 search migration and kept in sync by the same triggers. (The
  match-key tables can't serve this: they lead with the scope artist and keep diacritics.)
- Ranking: exact match > prefix > substring, then plays.
- Tests: every search operation is in `TestEveryOperationIsGuarded`'s admin-only set (a guest gets 401, with and
  without secure cookies) and the service refuses a guest context; a merged-away spelling finds its target; a
  dormant account's catalog doesn't appear (unless the admin opted in to zero-play entities); one- and
  two-character queries find names with and without diacritics.

## M0 finding

modernc.org/sqlite v1.64.0 (SQLite 3.54.1) ships FTS5 with the `trigram` tokenizer, including its
`remove_diacritics` option; trigram `MATCH` and `LIKE '%…%'` queries both use the index. No change to the decision.

## Consequences

- No in-memory index to warm up; search survives restarts.
- The FTS table adds write cost to merges and renames (trigger updates), acceptable at catalog scale.

## Amendment (2026-12-13): admin only

Owner decision (M8b). Search is the admin's tool, for finding what to fix; guests never see it.

- No Search item in a guest's navigation, no guest access to any search operation (the spec's default admin
  security, so `TestEveryOperationIsGuarded` covers each one as it lands), and no public-search setting:
  `search.public` is removed from the plan, and with it the guest path above (filtering hidden entities out for
  guests).
- `GET /api/viewer` has no search field: whether search shows is the session's role, which the frontend already
  knows, not a setting a guest needs to read (cleaner than a field that would always be false for guests).
- A guest's statistics are the overview and Rewind only (ADR-0012 amendment of the same day), so search adds
  nothing a guest could reach.
