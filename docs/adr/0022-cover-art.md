# 0022. Cover art

- **Status:** Accepted (lands in iteration 2, M12)
- **Date:** 2026-12-04

## Context

Covers make the dashboard readable, but fetching them from the browser would leak every visitor's IP to third
parties, need a looser CSP, and break when the archive is slow. Accepting image URLs from clients would be an SSRF
vector.

## Decision

- The server proxies and caches cover art from the Cover Art Archive, **by MBID only**: clients ask for
  `/api/art/{kind}/{id}` and the server looks up the MBID; no URL ever comes from a client.
- Outbound requests follow the allowlist and redirect rules of ADR-0020 (CAA and archive.org).
- Cached files live under `/data/cache/art` with an LRU size cap (`image_cache.last_accessed`); the cache is not
  backed up.
- The admin can override an entity's art (stored by entity ref, ADR-0028, so it survives a rebuild).
- Until M12, the UI shows generated placeholders.

## Consequences

- The CSP keeps `img-src 'self' data:`.
- Art fetching is bounded (size, timeout, concurrency) and failures fall back to the placeholder.
