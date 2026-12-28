# 0022. Cover art

- **Status:** Accepted; amended 2026-12-25 (see [Amendment](#amendment-2026-12-25-the-design-for-m12)) and
  2026-12-28 (see [Amendment](#amendment-2026-12-28-the-admins-own-cover-is-planned-by-itself))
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

## Amendment (2026-12-25): the design for M12

Owner decisions at the start of M12. They replace the decision above where they say otherwise: there is no `image_cache`
table, the client's request carries a signature, and the admin's own choice of a cover isn't part of it.

**Where covers come from.** Only the Cover Art Archive, and only for the release ListenBrainz names in a listen's
`caa_release_mbid`. Cassetta looks nothing up itself. Browsers get covers only from Cassetta, so the app's CSP stays as it is.

**Which cover belongs to what.** Computed from the listens that count (`excluded = 0`):

- An album has the cover most of its listens name.
- A track has the cover of its most-played album that has one, an artist that of their own most-played album that has one.
- An album that is hidden or excluded, or filed under an artist who is, never stands in for a track or an artist.
- A tie goes to the one heard first in local time, then to the MBID in byte order, never to a row id (ADR-0028).
- Without a cover, the UI shows the initials.

The three tables (`release_covers`, `track_covers`, `artist_covers`) are recomputed as a whole at the end of an import, a sync
or a change of the timezone (which can turn a tie around), and at startup when they are older than the statistics
(`covers_generation` differs from `db_generation`): after an upgrade, or a job that was killed. One pass over everything can't
differ from what a rebuild computes.

**The address and its signature.** `/api/art/{kind}/{id}?size=…&cover=…&sig=…`. Both values are HMAC-SHA-256 with a key only the
server has. `cover` stands for the cover: it is made from the kind, the id and the cover's release MBID. `sig` signs the kind, the
id and `cover`. Neither has a nonce or an expiry, so a cover keeps its address and browsers can keep it.

- The signature is verified first, from the address alone: until then only the setting and the key are read. Then
  the entity is looked up, and `cover` must be the one of its cover as it is now, else a 404.
- It says that Cassetta gave this address out. It is not the permission: whether the caller may see the entity is checked on
  every request that reaches the server, and a hidden one is the same 404 as a wrong signature. So is every cover for a guest
  while neither a timeframe nor a kind of Rewind is open to guests.
- A changed cover has another address, so browsers show it at once, with the next top list they load. An entity number that is
  used again for something else has another address too, unless it has the very same cover.
- The MBID itself is never sent, which is why `cover` is made with the key. Looked up at MusicBrainz, it could name an artist a guest must not see (ADR-0012).

**The key** is 32 random bytes, made at the first start and stored in `settings`. A new key makes every address given out
before invalid; pages get new ones with their next top list. It changes:

- on every rebuild (M11) and every restore (M9; the key is never in a backup, ADR-0019);
- when the admin runs `cassetta rotate-art-key`. A running server uses the new key at once, without a restart.

**Files.** Covers are stored in `/data/cache/art` as the archive sent them, at most 512 MiB. The one served longest ago goes
first: Cassetta sets a file's modification time itself when it serves it. It never relies on the access time, which `noatime`,
`relatime` and ZFS's `atime=off` leave stale. The directory can be deleted at any time and is not in the backup.
A stored file is checked to be a cover once per start, not every time it is served (ADR-0020). A request that has to wait until
others are checked waits as for a fetch: at most 10 s, and not once the server stops.

**Fetching.** A cover is fetched when it is first shown. The request waits for it for at most 10 s, and equal requests share one
fetch. At most 32 requests wait. At most 4 fetches run at once and 2 start per second; a failed one isn't tried again within the
request.

| The archive says | Cassetta |
|---|---|
| 404 from `coverartarchive.org` itself | remembers for 30 days that there is no cover, across restarts |
| 429 or 503 | pauses every fetch for `Retry-After`, at most 1 h (5 min when it names no time), and leaves that cover alone for 10 min more, so the others get their turn first |
| any other failure, a 404 after its redirect included | tries that cover again after 10 min; 5 failures in a row pause every fetch for 5 min |

Stored covers are served during a pause. The archive sees `cassetta/<version>`, without `CASSETTA_CONTACT`: its redirects would
pass the contact on, and the docs promise it to ListenBrainz only.

**What is accepted as a cover** is in ADR-0020 (amendment of the same day): the hosts, the JPEG checks and the headers.

**Answers.** A cover is a 200 with `Cache-Control: private, max-age=86400` and an `ETag`, or a 304. "No cover now" is always a
404, whatever the reason (wrong signature, hidden, none, switched off, archive down), so an outage doesn't fill the log with
server errors. Only a shutdown answers 503.

**The setting** `cover_art` is on by default. Off, Cassetta sends nothing to the archive and everyone sees initials.

**Accepted limits:**

- A browser may show a cover for up to a day after its album was hidden, if it had loaded it before.
- What is printed on a visible cover can name a hidden artist (ADR-0012).
- When the archive replaces the picture of the same release, Cassetta doesn't notice until the file is evicted or deleted.

**Not part of M12:** the admin's own choice of a cover (see the [amendment of 2026-12-28](#amendment-2026-12-28-the-admins-own-cover-is-planned-by-itself)).

## Amendment (2026-12-28): the admin's own cover is planned by itself

Owner decision. The admin's own cover is one PR after M11b ([#166](https://github.com/tilnp/cassetta/issues/166)), not part of M11a or M11b. It is an image the admin uploads, not another release's cover, so the `images` table with an MBID, planned until now, isn't built. It is
saved at once and doesn't go through the queue of edits (ADR-0011), because it changes no statistics. Where it is stored is decided with its own plan. Nothing in M11a may rule it out.
