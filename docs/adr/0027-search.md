# 0027. Search

- **Status:** Accepted (FTS5 trigram availability confirmed in M0); lands in iteration 3
- **Date:** 2026-12-04

## Context

Search should find artists, releases and tracks by any part of their name, including spellings that were merged
away, and must not leak what guests may not see.

## Decision

- An FTS5 virtual table `search_fts(text, kind UNINDEXED, entity_id UNINDEXED, tokenize='trigram')` over
  SearchFolded (ADR-0010) entity names and **all match keys**, so merged-away spellings still find their target.
  Kept in sync by triggers on every write path.
- **FTS yields candidate ids only.** The search service then joins the entity tables and filters **on the server,
  before ranking or paging**:
  - only entities with at least one counted listen in the current account (`EXISTS` on the listens indexes; for
    artists through `credit_artists(artist_id, credit_id)`); the admin may opt to include zero-play entities;
  - for guests, only visible entities (`visibility = 0`), so no count or total reveals a hidden item.
- Guests can search only when the admin turns on `search.public`.
- Queries shorter than 3 characters use a prefix match on the key indexes instead of FTS.
- Ranking: exact match > prefix > substring, then plays.
- Tests: a guest searching the exact name, or a merged-away spelling, of a hidden or excluded entity gets nothing;
  a dormant account's catalog doesn't appear.

## M0 finding

modernc.org/sqlite v1.64.0 (SQLite 3.54.1) ships FTS5 with the `trigram` tokenizer, including its
`remove_diacritics` option; trigram `MATCH` and `LIKE '%…%'` queries both use the index. No change to the decision.

## Consequences

- No in-memory index to warm up; search survives restarts.
- The FTS table adds write cost to merges and renames (trigger updates), acceptable at catalog scale.
