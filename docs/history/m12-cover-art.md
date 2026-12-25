# M12: cover art

Archived from [docs/TODO.md](../TODO.md) on 2026-12-25, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M12 Cover art

Issue: [#31](https://github.com/tilnp/cassetta/issues/31). Branch `feat/m12-cover-art`, one PR. Planned and approved on 2026-12-25; the
decisions are in [ADR-0022](../adr/0022-cover-art.md#amendment-2026-12-25-the-design-for-m12). If something
doesn't match the plan, stop and ask. If it outgrows one PR (80 commits), part 1 opens
and the work goes on in a branch stacked on it, rebased once part 1 is merged (owner, 2026-12-25).

**Start**

- [x] 0a. These slices, checked against the ADRs and the schema.
- [x] 0b. ADR-0012, 0019, 0020, 0022 and 0028 amended, digest, `schema.md`. Test: `TestDocLinksResolve`.

**A. Reaching the archive** (`internal/outbound`, `internal/caaclient`, `internal/caafake`)

- [x] 1. `Policy.Subdomains`. `TestClientAllowsSubdomains`: `dn1.ca.archive.org` passes; `evilarchive.org`, `archive.org.evil.test`,
      http, another port and user info are refused before a dial.
- [x] 2. `TestRedirectToAPrivateAddressIsRefused`: a redirect to an allowed subdomain whose DNS answer is private, also one that
      changes between lookups. It pins the check in the dialler's `Control` hook, so it passes at once.
- [x] 3. `caafake`: the redirect chain, 404, 429, 503, slow and broken bodies. One test per behaviour.
- [x] 4. The endpoint by build. `TestDefaultBuildIgnoresTheE2EBaseURL`, and with `-tags e2e` that it is used (`E2E_GO_PKGS`).
- [x] 5. `Front`. Tests: address, User-Agent without the contact, 2 MiB cap, cut-off body; 404, 429 and 503 with `Retry-After`, another
      status and a refused redirect as typed errors; no error text quotes the address.
- [x] 6. `CheckJPEG`. Tests: a valid one; PNG, HTML and a truncated one refused; a header that claims 65,000 × 65,000 refused without
      allocating; more than 100 scans refused; `FuzzCheckJPEG`.

**B. Which cover belongs to what** (`persistence`, `services/art`, `importexport`, `lbsync`, `cmd`)

- [x] 7. Migration `00006_covers.sql`. `TestInitSchema`; the cascades; up and down on a filled database.
- [x] 8. `isMBID` moves from `ingest` to `internal/domain/mbid`, its test with it.
- [x] 9. The choice as a pure function. Table tests for the rules, ties, IDs that aren't canonical, hidden and excluded albums; a
      property test: the order of the listens doesn't matter.
- [x] 10. The store: grouped reads on the read pool, streamed (ADR-0018: memory never grows with the listens), only the
      differences written, in short transactions. `TestEachCover`, `TestReplaceCovers`.
- [x] 11. `Recompute`. Tests: a second run writes nothing and leaves `db_generation`; a re-mapped listen changes the cover;
      incremental equals from scratch.
- [x] 12. It runs at the end of an import and a sync, before the outcome is stored. Tests: called when listens changed; a failure is
      logged and leaves the outcome; a shutdown cancels it.
- [x] 13. It runs at startup, under the job lock, when `covers_generation` differs. `TestCoversAfterUpgrade` from a v5 schema. (Readiness
      isn't handed to it, so it can't wait for it.)
- [x] 14. `cassetta check`: a track's or an artist's cover comes from a shown album; IDs are canonical. One broken database per invariant.
- [x] 15. The charts carry the cover's MBID internally. Tests: per list; none when its album or album artist is hidden; the cached
      entry stays role-free.
- [x] 16. `make bench`: the recompute at 1M listens, the import floor, the charts' p95. The numbers go into ADR-0013.

**C. Serving covers** (`services/art`)

- [x] 17. The key, made once at startup. Tests: 32 random bytes, kept on a restart, in no log line and no answer.
- [x] 18. Sign and verify. Tests: the same address for the same cover; another kind, id, MBID or key fails; fields can't run into each
      other; a new key works without a restart.
- [x] 19. The file cache. Tests: round trip; a crash leaves no half file; a deleted or damaged file counts as not cached; serving sets
      the file's time.
- [x] 20. The 512 MiB cap. Tests: the least recently served goes first; the size is counted again at startup; leftover temporary files
      are removed.
- [x] 21. A 404 is remembered for 30 days, across restarts. Test with a fake clock.
- [x] 22. The fetcher: shared, 4 at once, 2 per second, 10 s, 32 waiting. One test per limit; a caller who leaves doesn't end the fetch.
- [x] 23. Pauses and the 10 min memory. Tests: 429 and 503 with and without `Retry-After`, over 1 h, 5 failures, recovery; stored covers
      are still served.
- [x] 24. `Cover`. Tests per step and role: hidden since is the same 404 for a guest as a wrong signature; the admin gets the cover;
      switched off, nothing is sent; a changed cover and a reused entity number make the old address a 404.
- [x] 25. Shutdown: waiting requests get a 503 at once, `Close` waits for running fetches. Test with `-race`.

**D. API and command** (`openapi.yaml`, `internal/api`, `services/settings`, `cmd/cassetta`)

- [x] 26. `GET /api/art/{kind}/{id}`. Tests: `Cache-Control`, `ETag` and 304, problems stay `no-store`, a 400 for a bad kind or size, no
      address in the log.
- [x] 27. The headers. `TestArtHeaders` over a real server: each header for 200, 304, 404, 400, 405, 503 and a panic; every other
      route keeps the app's CSP.
- [x] 28. `cover` in the three charts. Tests: the addresses work as a guest; HTML or SVG put into the cache by hand is never sent;
      null without a cover or switched off; a sync that changes the cover changes the address; no answer contains the MBID.
- [x] 29. `PUT /api/settings/cover-art`. Tests: guest 401, CSRF 403, missing field 400, writer busy 503.
- [x] 30. Wired in `serve`. Test: import → chart → cover from the fake; with a cache that can't be written, the server still runs.
- [x] 31. `cassetta rotate-art-key`. Tests: old addresses are 404 on a running server; no database, another schema and a busy database exit 1.

**E. Web app**

- [x] 32. Covers in the rows, over the initials. Tests: loaded, null, failed (initials), tried again after the next refresh.
- [x] 33. The lead tiles use the large size. Tests on the overview and in the dialog.
- [x] 34. Settings › Cover art, admin only, saying what is sent to whom. One test per view state; saving refreshes the lists.

**F. End to end**

- [x] 35. `cassetta-e2e fake-caa` and its port. Tests: `ports.test.ts`, the command in both builds.
- [x] 36. `covers.spec.ts`: admin and guest see covers in all three browsers; switched off; archive down; axe.
- [x] 37. `make screenshots` with generated covers.

**G. Finish**

- [x] 38. Docs: usage, deploy, README, SECURITY, CHANGELOG, architecture, design.
- [x] 38a. The server's own errors are logged in full; of a line in Go's standard log only the source position is kept.
- [x] 38b. A stored cover is checked once per start. `TestAStoredCoverIsCheckedOnce`, `TestOneCheckAtATime`.
- [x] 38c. A cover's address names its cover, and the signature is verified before the entity is looked up. `TestTheSignatureComesFirst`.
- [x] 38d. Found in their review: only the refused file is removed (`TestOnlyTheRefusedFileIsRemoved`); the wait for a check ends with
      the request, at a shutdown and after 10 s (`TestTheWaitForACheckEnds`).
- [x] 39. Reviews (`/code-review`, `/security-review`, two `bug-reviewer` passes), fixes, `make docker-test`, `make e2e-browsers`, PR #129.
