# M4: auth, setup, settings

Archived from [docs/TODO.md](../TODO.md) on 2026-12-23, unchanged. "Above" and "below" may point to another file in
[this folder](README.md).

## M4 Auth, setup, settings (done, PR #5 merged 2026-12-07)

Re-checked against ADR-0002/0004/0012/0014/0015/0016/0017/0020/0021/0024/0025 and schema.md on 2026-12-07. The
parameters ADR-0015 left open are fixed in its [M4 amendment](../adr/0015-auth-and-roles.md#amendment-2026-12-07-m4-details),
the timeframe kinds in ADR-0014's. Changes from the plan:

- **Order:** the password package before the command and the config that parse its hashes; the session store before
  login; the API gate (roles, CSRF) before the first endpoint; setup (the first admin-only operation) before the
  spec-generated guest test, so the test runs against a real admin operation and every later endpoint is covered as
  it lands; the binding-error slice after the sync schedule, the first body with a value the validator accepts and the
  decoder rejects (`6.0` for an integer).
- **Added:** a password change ends every session (ADR-0015 amendment); `/api/` paths outside the spec are 404 in
  the gate (fail closed); the CSRF test is generated from the spec too; the timezone change runs as a background job
  with a status, and wakes the startup rules check so readiness returns without waiting for its backoff.
- **Guest-visible timeframes** are stored and enforced in `services/period` here; the stats operations that call it
  come in M7, and so does the guest's list of usable kinds (the timeframe picker's data).

Slices:

- [x] `domain/password`: `Hash` (argon2id PHC string), `Parse` (bounds of the ADR-0015 amendment), `Verify`
      (`subtle.ConstantTimeCompare`). Tests: a hash verifies its password and refuses another; the PHC fields are
      the ADR's parameters (64 MiB, t=3, p=4, 16-byte salt, 32-byte key); two hashes of one password differ (salt);
      `Parse` refuses each malformed or out-of-bounds form with an error that never quotes it; a hash from other
      parameters within bounds verifies (an OpenSSL reference vector); a `Hash` never formats or logs its PHC string.
      Done: green
- [x] `cassetta hash-password`: the password from stdin (a terminal: twice, no echo; a pipe: the first line),
      15–1,024 characters, the PHC string on stdout. Tests: piped input → a hash that verifies; too short, too long,
      empty, or two different terminal entries → exit 1 and nothing on stdout; the password never on stdout or stderr.
      Done: green
- [x] Config: `CASSETTA_ADMIN_PASSWORD_HASH` required and parsed (`*_FILE` too). Tests: unset → an error naming the
      variable; malformed or out of bounds → an error naming the variable, never the value; a valid hash loads. The
      serve tests, the e2e config and `scripts/docker-test.sh` set one. Done: green. Only `serve` requires it
      (`config.LoadServe`): `check` and `healthcheck` need no password; `make docker-test` also checks that a
      container without it refuses to start
- [x] Session store: sqlc queries to create, find by hash, touch, delete one, delete expired, delete all. Tests:
      round-trip; delete; expired rows deleted by cutoff, live ones kept; session writes never bump `db_generation`
      (the M3 generation test's promise). Done: green
- [x] `services/auth` sessions: create (32 random bytes; only the SHA-256 stored), look up (idle 7 d, absolute 30 d),
      touch at most once a minute (a failed touch doesn't fail the lookup), logout. Tests with a fake clock: each
      expiry on both sides of its boundary; an expired session's row is deleted when presented; logout deletes the
      row; the database never holds the token; a malformed token is a guest without a query. Done: green. The
      lookup returns a role, so `domain/access` (`Guest`, `Admin`, `RoleOf`, `RequireAdmin`; no role is a guest)
      moved here from the roles slice; a failed lookup is an error with the guest role (fail closed)
- [x] Login backoff (`services/auth`): per client key, 4 free attempts, then 1 s doubling to 15 min; every attempt
      counts until it succeeds; success clears; forgotten after 24 h; at most 10,000 keys. Tests with a fake clock:
      each rule; 20 parallel attempts from one client → at most 5 checked. Done: green
- [x] Login (`services/auth`): rate limit first (no password check while waiting), then at most 2 verifications at
      once (10 s wait → 503), then a new session; the presented session is deleted. Tests: wrong password, empty,
      over-long and a malformed stored hash → the same `errs.ErrUnauthorized`; waiting → `RateLimitedError` without
      calling the verifier; success deletes the old session; the log lines hold no password, token or address.
      Done: green
- [x] A password change ends every session: `auth.Service.EnsureCredential` at startup compares the SHA-256 of the
      configured PHC string with the setting `admin_credential`. Tests: same hash → sessions kept; another hash or none
      stored → all deleted and the new fingerprint stored. Done: green
- [x] Client IP (`internal/api`): the peer, or behind a trusted proxy the rightmost untrusted `X-Forwarded-For` entry;
      rate-limit key = IPv4 address or IPv6 /64 (IPv4-mapped unmapped). Tests: `X-Forwarded-For` from an untrusted
      peer is ignored; trusted chains, several headers, malformed entries, IPv6. Done: green
- [x] Roles: the spec's top-level security (admin), health
      operations `security: []`; the API gate resolves the session cookie and refuses an admin-only operation without
      one (401) before validation; an `/api/` path outside the spec is 404 (405 for another method of a spec path),
      before its body is read. Spec lint test: every operation's security is admin, public or mixed, and the public
      and mixed ones are listed by "METHOD path" (the embedded spec rewrites operation ids). Tests against a test spec:
      admin-only without a session → 401 (an invalid body too), with one → reaches validation; mixed → both roles.
      Done: green
- [x] CSRF (ADR-0015): `X-Cassetta-CSRF: 1` and `http.CrossOriginProtection` on every mutation of a spec operation,
      before the session lookup and the body. Tests: missing header → 403, a cross-site `Origin` → 403,
      `Sec-Fetch-Site: cross-site` or `same-site` → 403, same-origin or a non-browser client with the header → passes,
      `GET` unchecked, unknown paths still 404/405. Done: green
- [x] Session endpoints (spec first): `POST /api/session` (login, public), `DELETE /api/session` (logout, mixed),
      `GET /api/session` (role, mixed); wired in `serve` with the startup credential check. A password over 1,024
      characters is the same 401 (review fix below; it was a 400). Tests: cookie attributes
      (`__Host-` name, `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/`, `Max-Age`; `cassetta_session` without
      secure cookies); every login failure → byte-identical 401 bodies apart from the request id; 429 with
      `Retry-After`; logout clears the cookie and deletes the row; an end-to-end serve test logs in and out. Done:
      green
- [x] First-run setup (spec first): `GET /api/setup` (public: complete or not), `POST /api/setup` (admin) creates the
      current account. The name is stored as submitted (`domain/account.UsernameRule`: only graphic characters, no
      white space at either end); the log never names it. Tests: a guest → 401; a second setup → 409; concurrent setups → one 201; a username that is
      empty, over 64 characters, padded with spaces or holds a control or format character → 400 naming
      `/lbUsername`. Done: green
- [x] Spec-generated tests: every admin-only operation refuses a guest (no cookie, a malformed cookie, an expired
      session; also an unknown token and an idle session) with 401 even with the CSRF header; with a valid session it is not refused; every mutation without the
      CSRF header → 403. A test spec with an operation the gate doesn't protect makes it fail. Done: green
- [x] Settings read (spec first): `GET /api/settings` (admin): LB username (null before setup) and timezone; the
      timezone's rebuild status, the guest timeframes and the sync schedule join it in the slices that add them.
      Tests: a fresh database's defaults; after setup the username; a guest → 401. Done: green
- [x] Settings: timezone (spec first): `PUT /api/settings/timezone` → 202 and the rebuild runs in the background under
      the job lock (status running → ok/failed); 409 while another job holds the lock; an invalid zone → 400. Works
      while `/readyz` is 503 (ADR-0014 amendment). Tests: a rebuild through the API; busy → 409; with an invalid
      stored zone, setting a valid one makes `/readyz` 200 without a restart (and without waiting for the backoff);
      shutdown waits for a running job. Done: green
- [x] Settings: guest-visible timeframe kinds (spec first): `PUT /api/settings/guest-timeframes`. Tests: round-trips;
      an unknown kind → 400 naming the item; a duplicate → 400; the default is all-time, year, month. Done: green
- [x] Settings: sync schedule (spec first): `PUT /api/settings/sync-schedule` with `enabled` and `intervalHours` (1,
      2, 3, 4, 6, 8, 12 or 24, aligned to local midnight by the M6 scheduler); default on, 6. Tests: round-trips; any
      other interval → 400 naming `/intervalHours`. Done: green
- [x] Generated-server binding and body-decoding errors (`ErrorHandlerFunc`, `RequestErrorHandlerFunc` in
      `internal/api/router.go`) become a 400 naming the parameter or field and the rule, and the debug log says why,
      never with the value (M1 code-review finding). Test: `{"intervalHours": 6.0}`, which the validator accepts and
      the decoder rejects → 400 `/intervalHours` `type`, the log line without `6.0`. Done: green
- [x] Guest-hidden timeframes refused server-side: `services/period.Authorize(ctx, kind)`. Tests per kind: a guest
      with the kind hidden → `errs.ErrForbidden`, shown → allowed; the admin → always allowed; an unknown kind → 400.
      Done: green
- [x] Docs: architecture (status, middleware order, packages), README (`cassetta hash-password`, `$` in `.env` and
      Compose, trusted proxies), schema.md (settings keys), `.env.example`, the feature table. Done: `make check` green

### Review (2026-12-07)

`/security-review` on the branch diff: no finding at its bar (the gate's route lookup is the dispatcher's, its
classification fails closed, CSRF runs before the session lookup, only token hashes are stored, the password check is
constant-time, logs hold no secret, all SQL is static sqlc). Below its bar: `GET /api/setup` is public by design; the
test-only hashes in the e2e config and `scripts/docker-test.sh` are of test passwords.

Full-area review (`bug-reviewer`, fresh contexts), pass 1. Areas: A auth core (`domain/password`, `domain/access`,
`services/auth`, session store, config, `hash-password`), B HTTP gate and endpoints (`internal/api` gate, client IP,
session, setup, settings, timezone, binding, validator, handler, router, the spec), C setup, settings, period,
timezone job and serve wiring. Every manifest complete. No critical or major finding. Branch review (`/code-review`,
high): 2 important, 4 nits, overlapping the reviewers'. Fix slices, each with a failing test first:

- [x] Logout logs "admin signed out" only when a session was deleted; a login's rotation of the cookie's session
      logs no sign-out (A, 60; code-review nit). Test `TestLogoutLogsOnlyAnEndedSession`
- [x] Deleting an expired session that was presented waits at most `touchTimeout` for the writer, like the touch
      (code-review important; A, 35). Test `TestAuthenticateBoundsTheExpiredDelete`
- [x] A timezone change records its outcome before it releases the job lock, so a later change's status is never
      overwritten (C, 55; code-review nit). Test `TestStatusOfALaterChangeIsKept`
- [x] No timezone change starts once shutdown has begun: `timezone.Service.Close` refuses new ones (503) and waits
      for a running one; `serve` calls it (code-review important; C, 30). Test `TestCloseRefusesNewChanges`
- [x] An over-long login password is the same 401 as a wrong one (ADR-0015 amendment): the spec's `maxLength` goes;
      the service refuses it without a verification (B, 55). Test `TestEveryFailedLoginIsTheSame401` with the real
      service
- [x] A body sent to an operation that takes none is ignored, not a 400 or 413 the operation doesn't declare (B, 60);
      the gate drops it unread. Where else: the 503 of an unwired service was undeclared on setup and settings
      operations (now declared). Spec-generated test `TestEveryAnswerIsDeclared` (every operation as the admin, every
      answer validated against the spec; a new operation with a body needs a sample one), and the guard test now
      validates its 401 and 403 answers too
- [x] A JSON body must be UTF-8 without lone surrogate escapes (RFC 8259, RFC 7493): 400 `parse`, so no string is
      silently stored with U+FFFD (C, 70). Tests `TestStrictJSONRefusesInvalidUnicode`, `TestSetupRefusesInvalidUnicode`,
      `FuzzStrictJSON` (1.2M inputs, no panic). Where else: every JSON body goes through this check; no operation
      takes a string parameter yet, so M7 has a slice for them
- [x] `CASSETTA_ADMIN_PASSWORD_HASH_FILE` unreadable (or set twice) reports that error only, not also "required"
      (code-review nit). Test `TestAdminHashFileErrorIsNotAlsoRequired`
- [x] At the 10,000-client bound the least recently seen client is dropped, as ADR-0015 says: a refused attempt
      counts as seen (A, 45: below the bar, taken because the code contradicted the ADR's text; it dropped a client
      that kept trying while it waited, which then started over). Test `TestRefusedAttemptsKeepAClientTracked`

Not fixed (below the bar, confidence < 50, or not a defect in this milestone), with the reason:

- A client that hangs up while its login waits for a verification slot is logged as an error-level 500 (B, 40;
  code-review nit). No leak and no wrong answer: how a client's hang-up is logged and counted is a choice for every
  handler (imports and sync meet it more), so it is an open question for the owner, not a one-off fix here.
- A failed `last_seen_at` touch is tried again on the next request, so while a long job holds the writer each admin
  request waits up to 1 s (A, 35). Bounded by design (1 s); the expired-session delete got the same bound above.
- At the bound, a new client's eviction scans the 10,000 tracked clients under the mutex, about 50–100 µs (A, 30):
  CPU only, no wrong answer.
- The 2-slot verification queue is global: a flood of logins from many keys (an IPv6 /48 has 65,536 /64s) can make
  the admin's own login wait over 10 s and get 503; existing sessions keep working (A, 30). This is the specified
  design, not a coding slip: an owner question (e.g. a slot reserved for clients that signed in before).
- `Login` is not atomic (rotation delete, then create): a failed create costs the admin the session they were
  replacing (A, 25). Negligible: they were signing in.
- The gate's classification would treat every operation as public if the spec's top-level `security` were removed
  (B, no confidence given): `TestSpecSecurity` fails first, so it can't ship.
- A dormant account with the same name would make setup 409 forever (C, unreachable: nothing in M4 makes an account
  dormant). The user-change work (ADR-0016) must reactivate it instead.
- `/livez` and `/readyz` declare no 500 (found while fixing the undeclared statuses): from M1, and a panic there is
  the only way to get one; left for the owner with ADR-0021's "only the health body".

Pass 2 (fresh `bug-reviewer`s on the changed areas: auth, config and timezone; the API gate and strict JSON). Every
manifest complete. Auth, config, timezone: every fix confirmed, no new defect; one minor at 30, not fixed (a client is
forgotten 24 h after its last attempt let through, not its last refused one: at most 15 minutes earlier, after a day
of quiet). API: one major and three minor:

- [x] A JSON body with a malformed Content-Type parameter (`application/json; charset`, `Application/JSON; x`)
      skipped the UTF-8, surrogate and trailing-data checks, while kin-openapi still read it as JSON (lowercased, cut
      at `;`): the lone-surrogate name was stored (major, 90). StrictJSON now checks a body as JSON by the same
      lenient reading, and one without a Content-Type too. Tests `TestStrictJSONChecksEveryJSONContentType`,
      `TestSetupRefusesInvalidUnicodeWhateverTheContentType`. Where else: no other code reads the Content-Type
- [x] The spec-generated answer test also sends every operation with a body one over the cap (413) and one of
      another media type (415), so an operation that doesn't declare them fails (minor, 70; checked by removing a
      413 from the spec). Test `TestEveryAnswerIsDeclared`
- [x] The spec's rule list names `trailingData` (more than one JSON value), which "parse" was said to cover (minor,
      55)

Not fixed: a non-spec path (the SPA, the fallback) still has its body read by StrictJSON, up to 1 MiB, so `GET /x`
with body `{` is a 400 (minor, 40): outside the spec, bounded, and no operation's answer.

Pass 3 (a fresh `bug-reviewer` on the strict-JSON change): the Content-Type fix holds (a differential test of 3M
random Content-Types against kin-openapi's reading found no gap). No critical or major finding; three minor ones,
older than this diff, in how a 400 names its rules:

- [x] Several failures on one object (`{"x":1}` to `POST /api/setup`: an unknown property and a missing one) were one
      `invalid` at the body: kin-openapi's JSON Schema validator keeps the causes only in the error's Origin. The
      collector reports them (90). Test `TestEveryFailureIsListedWithItsRule`
- [x] An unknown property is `additionalProperties` whichever validator the schema gets; kin-openapi's legacy one (a
      schema with a `$ref` inside: `GuestTimeframes`) called it `properties` (55). Test
      `TestEveryFailureIsListedWithItsRule`
- [x] The spec's rule list names `invalid`, `nonEmpty` and `ianaZone` too, and a test keeps it naming every rule the API's
      code emits (60). Test `TestSpecNamesEveryRule`


Pass 4 (a fresh `bug-reviewer` on the rule changes): no path leaks a value, the recursion ends, nothing is listed
twice. No critical or major finding; two minor:

- [x] A rule kin-openapi produces reaches a 400 only as a JSON Schema keyword or a rule the spec names: its legacy
      validator called a forbidden null `nullable` (an OpenAPI 3.0 word; the JSON Schema validator says `type`), which
      the rule-name test couldn't see (70). `schemaRule` passes keywords through, maps the legacy names, and makes
      anything else `invalid`. Tests `TestEveryFailureIsListedWithItsRule`, `TestSchemaRuleIsAlwaysNamed`
- Not fixed: a JSON Schema validator error under a `$ref` with several causes is reported as one `invalid` at the
  `$ref` (40). Unreachable with the current spec (it needs a 2020 keyword such as `const` beside an inner `$ref`).

Passes 3 and 4 found no critical or major finding, so the loop ends there (ADR-0023); the pass-4 fix (`schemaRule`)
had no further pass.

### Handoff (M4, 2026-12-07)

- **Done:** every M4 slice: argon2id hashes (`domain/password`) and `cassetta hash-password`; the required
  `CASSETTA_ADMIN_PASSWORD_HASH`; sessions (hashed tokens, idle and absolute expiry) and login (per-client backoff,
  2 verifications at once, rotation); a changed hash ends every session; client IP through trusted proxies; the API
  gate (roles from the spec's security, CSRF on every mutation, 404 outside the spec); `/api/session`, `/api/setup`,
  `/api/settings` with the timezone change in the background, guest timeframes and the sync schedule; binding errors
  named; `services/period.Authorize`; the spec-generated guard and answer tests. Reviews: `/security-review` (no
  finding), `/code-review` (6: 5 fixed, 1 open as question 22), `bug-reviewer` pass 1 (3 areas, 5 minor at ≥ 50
  fixed, 1 below the bar fixed), pass 2 (1 major and 2 minor fixed), pass 3 (3 minor fixed), pass 4 (1 minor fixed).
  `make check` and `make docker-test` green.
- **PR:** https://github.com/tilnp/cassetta/pull/5 (open, waiting for the owner's review).
- **Decisions taken in M4 for the owner to confirm in review:** everything in the ADR-0015 M4 amendment (argon2id
  64 MiB/t3/p4, 15–1,024 characters, sessions 7 d idle and 30 d absolute, the `__Host-` cookie, CSRF header plus
  `CrossOriginProtection`, backoff 5 free then 1 s doubling to 15 min per IPv4 or IPv6 /64, at most 10,000 clients,
  no lockout, 2 verifications at once, the `admin_credential` fingerprint) and in the ADR-0014 one (guests see
  all-time, year and month by default); `GET /api/setup` is public (a boolean); the timezone change's status lives
  in memory; the CSRF header isn't a spec parameter (M8's client adds it); a JSON body must be UTF-8 without lone
  surrogates; an operation without a body ignores one; every 400 rule is a JSON Schema keyword or one the spec
  names.
- **Open (owner):** questions 20 (the global verification queue), 21 (password normalization) and 22 (how a client's
  hang-up is logged) below; none blocks.
- **Next:** the owner reviews the PR. M5 after the merge; its upload operation must skip `StrictJSON` (noted in
  its first slice).

### Owner decisions on questions 20 to 22 (2026-12-07)

The owner answered the PR #5 questions and confirmed the defaults (guests see all-time, year and month; sessions 7
days idle, 30 days absolute):

- **20:** accept the shared cap of 2 verifications; ADR-0015 records it as an accepted risk, mitigated by rate
  limiting at the reverse proxy.
- **21:** normalize passwords before hashing and verifying, in the form NIST SP 800-63B names, in `cassetta
  hash-password` and at login. SP 800-63B-4 section 3.1.1.2 (the version ADR-0015 cites; 800-63-3 allowed NFKC or
  NFKD) says the verifier SHOULD apply "the normalization process for stabilized strings using the Normalization Form
  Canonical Composition (NFC)", before hashing, and counts each code point as one character. UAX #15 section 12.1:
  that process aborts on a code point with General_Category=Unassigned in the Unicode version normalizing (17.0.0 in
  the pinned `x/text`).
- **22:** a client's hang-up (its request's context canceled) is logged at info level with `aborted=true`, not as an
  error-level 500.

Slices:

- [x] ADR-0015: the shared verification queue as an accepted risk; the README tells the operator to rate-limit
      `POST /api/session` at the proxy. Done: docs
- [x] The fold lint allows `golang.org/x/text/unicode/norm` (nothing else of its list) in `internal/domain/password`
      too. Test `TestCheckFoldingReportsEachUse` (fixtures: `domain/password` may import `norm`, not `cases` or
      `strings.ToLower`; `domain/passwordx` may not import `norm`). Done: `foldImportsAllowed`; CLAUDE.md and the
      architecture name the exception
- [x] `domain/password.Normalize`: NFC under the stabilized-strings process (an unassigned code point or invalid
      UTF-8 is an error that never quotes the input); `New` and `Verify` normalize. Tests: a hash of the composed "č"
      (U+010D) verifies the decomposed one (c + U+030C) and the other way round; a password with an unassigned
      code point hashes to an error and verifies nothing; ASCII is unchanged. Done: `normalize_test.go` (also: NFC,
      not NFKC; a hash another tool made of the NFC form verifies; `Chars` counts code points of the NFC form)
- [x] `cassetta hash-password` and login check lengths in code points of the normalized password (15 to 1,024; login
      only the maximum, as a hash from another tool may be shorter) and refuse an unassigned code point (hash-password:
      exit 1 with a fixed message; login: the same 401). Tests in `hashpassword_test.go` and `login_test.go`; through
      the API, a login typed decomposed with a hash of the composed password signs in. Done: the limits are
      `password.MinChars`/`MaxChars`, and `password.MaxBytes` (16 bytes a character: a test checks every assigned
      character's decomposition) bounds the raw input, so 1,024 Hangul syllables typed as jamo fit; the spec's
      password description says NFC (`TestALoginTypedDecomposedSignsIn`)
- [x] A client's hang-up: the error writer aborts the connection (`http.ErrAbortHandler`) instead of writing a 500
      when the error is a cancellation and the request's own context was canceled; the access log line is info with
      `aborted=true`, and no error-level line is written. Tests: a canceled login waiting for a verification slot;
      a server-side cancellation with the client still there stays a 500. Done: `hangup_test.go` (a real server and
      client: info, aborted, status 0, no warn or error line), and in `services/auth` the canceled login returns the
      cancellation, not the 503 (`TestACanceledLoginWaitingForASlotReturnsTheCancellation`)
- [x] ADR-0015 (normalization), ADR-0025 (hang-ups), CLAUDE.md (the lint rule and the digest), README, the PR
      description. Done: also ADR-0010 (the lint's one exception), the ADR index, the architecture's logs and the
      spec's password description

### Handoff (M4 owner decisions, 2026-12-08)

- **Done:** questions 20 to 22 as the owner decided, each slice test first, `make check` green on every push, all on
  PR #5 (https://github.com/tilnp/cassetta/pull/5), whose description now records the decisions. The PR stays
  ready for review.
  - Q20 is an accepted risk in ADR-0015 and the README.
  - Q21: passwords in NFC, per NIST SP 800-63B-4 (which names NFC, not NFKC or NFKD), in `hash-password` and at
    login.
  - Q22: a client's hang-up is an aborted request at info level.
- **Next:** the owner reviews PR #5. M5 after the merge.
- **Open:** question 23 (identity keys and long runs of combining marks), found in the review below; the owner
  answered it on 2026-12-08 (next section). One note for the owner: an existing hash of a password with a decomposed character (typed before this
  change) no longer verifies. Re-run `cassetta hash-password` for it; an ASCII or NFC password is unaffected.

### Review of the decision commits (2026-12-08)

Scope `d9b4f6b..ee889e8`: password NFC, refusing unassigned characters, the length limits, hang-up logging, and the
lint exemption. One area. The `bug-reviewer` coverage manifest is complete: every file read, none skipped.

- **`/security-review`:** no finding at its bar. It confirmed:
  - Only canonical equivalence collapses, and Verify accepts nothing New would refuse.
  - Every refusal is the same 401, and no log line or message holds the password.
  - The abort panic skips no check and hides no failed login: the backoff counts at `Begin`.
  - The comparison is still constant time.
- **`bug-reviewer` (fresh pass):** no critical or major finding, so the loop ends after this pass.
  - Fixed, with a failing test first (f62b6c9), confidence 60: x/text's NFC follows the Stream-Safe Text Format and
    inserts U+034F after 30 non-starters in a row, so two canonically equivalent spellings hashed differently.
    `Normalize` now refuses such a password (`ErrLongMarkRun`).
    - Same pattern elsewhere: `domain/keys.Fold` (a probe confirmed it). Not fixed, because a fix changes key
      output (a key version bump and a rebuild, ADR-0010/0028): open question 23.
    - `domain/search` removes every Mn mark, U+034F included, so it isn't affected.
  - Dropped, below 50:
    - Confidence 35: after the 8 s shutdown grace, net/http's forced close is logged as a client's hang-up.
      `serve` still logs "server stopped with an error".
    - Confidence 30: a hang-up after the verification logs two warn lines about session cleanup. That is noise;
      nothing is issued.
    - Confidence 25: ADR-0015 said invalid UTF-8 gets the same 401, but the API refuses such a body with 400 first.
      The ADR wording is corrected.
  - Note fixed (c78aef4): both "over MaxBytes" test cases were under MaxBytes. They now exceed it and check that.
  - Note kept: `password.Normalize` is exported, so other packages could apply NFC unseen by the fold lint. Nothing
    does.
- **Also fixed (16fe34d):** my edits had left raw combining marks, jamo and a U+034F in string literals. A decomposed
  "č" looked like the composed one, and an editor normalizing the file would have silently weakened the tests. They
  are now `\u` escapes. A future `cfcheck` rule could refuse combining marks or non-NFC text in Go string literals
  (not done: it is a new repo-wide rule).

### Owner decisions on the review (2026-12-08)

- Refusing a password with more than 30 combining marks in a row (`ErrLongMarkRun`): confirmed.
- **Question 23:**
  - Fix `domain/keys` now, as key version 1: nothing is released and no data is deployed, so there is no version
    bump.
  - Re-pin the golden tables.
  - Canonically equivalent spellings with more than 30 marks in a row key alike. ADR-0010 explains the approach.
  - Escaped golden rows hold two such spellings with one key.
- **`cfcheck`:**
  - No raw combining mark (Mn, Me) or format character (Cf) in a Go string or rune literal anywhere in the repo;
    write `\u` escapes.
  - The allowlist may name only testdata files that need raw text, and none is expected.
  - A test shows a raw decomposed "č" in a literal is caught.

Slices:

- [x] `cfcheck` checks Go literals: `archtest.CheckGoLiterals` reports a raw Mn, Me or Cf character inside a string
      or rune literal of any repo Go file, with its position. `GoLiteralAllowlist` is empty, and a test allows only
      testdata paths in it.
      - Tests: `TestCheckGoLiterals`:
        - Reported: a raw decomposed "č" in a string literal, and a raw mark in a rune literal, a raw string, an
          enclosing mark (Me) and a Cf.
        - Not reported: a comment, an escape, a precomposed letter, a non-Go file, an allowlisted file.
      - `TestRepoGoLiteralsHaveNoRawMarks`, which `make cfcheck` runs.
      - The 5 raw marks in tests today (credits, keys ×2, resolve, search) become escapes.
      - Docs: the Makefile, CLAUDE.md, the README and ADR-0023.
      - Done: `goliterals.go` scans tokens with `go/scanner`, so a file with syntax errors is still checked. It
        reported 7 raw marks on 5 lines, all now escapes.
- [x] `golden.Escape` also escapes combining marks (Mn, Me).
      - Test `TestEscape`: a decomposed "ö" gives `o\u0308`.
      - The keys v1 table's decomposed "Björk" row is rewritten escaped and the table re-pinned. Key output is
        unchanged, and the resolve table holds no raw mark.
      - Done: one row changed in the diff, `Bjo\u0308rk`, and `goldenSHA256[1]` is re-pinned.
- [x] `domain/keys`: canonically equivalent spellings with more than 30 combining marks in a row key alike, as key
      version 1.
      - Test `TestFoldLongMarkRuns`, failing first: pairs with the marks in another order, precomposed vs
        decomposed, and a mark inside the run give the same `Fold`, `Track` and `Release` keys. Two marks of one
        class in another order (not equivalent) stay apart.
      - Escaped golden rows for two such spellings, each with one key; the table re-pinned.
      - ADR-0010 explains the approach.
      - Done: `nfc` in `fold.go`. When x/text inserted a U+034F, it normalizes the canonical decomposition instead,
        so the inserted U+034F stays, deterministically.
        - `TestFoldKeysEquivalentMarkOrdersAlike` adds seeded random runs of up to 80 marks; it fails without the
          fix.
        - The two golden rows are escaped; no other row changed. `goldenSHA256[1]` is re-pinned.
- [x] Docs: ADR-0010, the open question 23 row, the PR description and the handoff.
      - Done: also the CLAUDE.md digest (0010, 0023) and the ADR index.

### Handoff (M4 review decisions, 2026-12-08)

- **Done,** each slice test first with `make check` green on every push, all on PR #5
  (https://github.com/tilnp/cassetta/pull/5), whose description records them. The PR stays ready for review.
  - Long-mark passwords are refused (confirmed).
  - `cfcheck` refuses a raw combining mark or format character in any Go literal (7 existing ones escaped).
  - Golden tables escape combining marks.
  - Identity keys of canonically equivalent spellings with more than 30 marks in a row are now one key, still key
    version 1, with the table re-pinned.
- **Next:** the owner reviews PR #5. M5 after the merge.
- **Open:** none.
