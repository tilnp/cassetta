# 0027. Search

- **Status:** Parked 2026-12-29, not built
- **Date:** 2026-12-04

This record described a search over artists, albums and tracks, for the admin, as the way to find what to edit (ADR-0011). It was not
built, and it is not planned for a version.

One decision in it holds: **guests never search** (2026-12-13). Statistics for guests are on the overview and in Rewind only (ADR-0012),
and `GET /api/viewer` has no search field.

The number stays taken, because code and other records refer to it. If search is planned again, this record is written anew. The text
as it was is in the tag [v0.5.0](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/adr/0027-search.md). `domain/search` has only the
fold for it (ADR-0010).
