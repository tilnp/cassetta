# 0015. Authentication and roles

- **Status:** Accepted; amended 2026-12-07 for M4 (see [Amendment](#amendment-2026-12-07-m4-details)) and
  2026-12-13 (see [Amendment](#amendment-2026-12-13-guest-access-enforced-and-exposed)) and 2026-12-14 (see
  [Amendment](#amendment-2026-12-14-the-top-list-cap)) and 2026-12-23 (see
  [Amendment](#amendment-2026-12-23-a-queued-login-at-a-shutdown),
  [Amendment](#amendment-2026-12-23-the-wait-for-the-databases-writer),
  [Amendment](#amendment-2026-12-23-accepted-limits-of-the-sign-in-limiter)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-sessions-survive-a-restore),
  [Amendment](#amendment-2026-12-25-guest-access-to-rewind)) and 2026-12-27 (see
  [Amendment](#amendment-2026-12-27-the-cards-of-rewind)) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-no-calendar-periods-for-guests),
  [Amendment](#amendment-2026-12-29-the-password-in-the-database)) and 2026-12-30 (see
  [Amendment](#amendment-2026-12-30-changing-the-password-in-settings))
- **Date:** 2026-12-04

## Context

Cassetta has one owner (admin) and any number of anonymous guests who may view what the admin allows. It is
reachable from the internet behind a reverse proxy, so every request must be assumed hostile.

## Decision

- **Roles:** admin and guest. No accounts for guests, no web signup.
- **Admin credential:** an argon2id hash. Until 0.6 it came from `CASSETTA_ADMIN_PASSWORD_HASH`; since 0.7 it is in the database and set with a
  one-time code from the log ([Amendment](#amendment-2026-12-29-the-password-in-the-database)), so there is still no "first visitor becomes
  admin" race.
- **Sessions:** random 256-bit tokens; the database stores only their SHA-256 (`sessions.token_hash`), with
  created / expires / last-seen times. The cookie is `HttpOnly`, `Secure` (unless explicitly disabled for plain HTTP
  on a trusted network), `SameSite=Strict`, `Path=/`. Logout deletes the row. Idle and absolute expiry.
- **CSRF:** every state-changing request needs a custom header (e.g. `X-Cassetta-CSRF: 1`) that a cross-site form
  can't send, on top of `SameSite=Strict`, and the server checks `Origin`/`Sec-Fetch-Site` when present.
- **Login rate limit** per client IP with exponential backoff; the same 401 for every failure (ADR-0025). Client IPs
  come from `X-Forwarded-For` only for proxies in `CASSETTA_TRUSTED_PROXIES`.
- **Authorization is enforced in services**, not only in handlers or the UI: guest-visible timeframes, hidden
  entities and admin-only operations are checked where the data is read. A spec-generated test asserts that every
  admin operation refuses a guest (M4).

## Consequences

- The admin changes the password in Settings, or with `cassetta set-password` on the server (until 0.6: by changing an env value and restarting). Either ends every session.
- No user table, no password reset flow, no email.

## Amendment (2026-12-07): M4 details

The decision above left the parameters open. M4 fixes them; each is checked by a test named in [M4's slices](https://github.com/tilnp/cassetta/blob/v0.5.0/docs/history/m4-auth-setup-settings.md).

- **Password hash:** argon2id (RFC 9106, version 19) as a PHC string (`$argon2id$v=19$m=65536,t=3,p=4$<salt>$<key>`,
  unpadded standard base64): 64 MiB, 3 passes, 4 lanes (RFC 9106's second recommended option), a 16-byte random salt,
  a 32-byte key. `cassetta hash-password` reads the password from standard input (twice and without echo on a
  terminal), never from an argument, and refuses one under 15 or over 1,024 characters (NIST SP 800-63B-4 for a
  single-factor password), counted in its normalized form (next point).
- **Normalization** (owner decision, 2026-12-07): before hashing and before verifying, `domain/password.Normalize`
  puts the password in Unicode NFC, the form NIST SP 800-63B-4 section 3.1.1.2 names ("the normalization process for
  stabilized strings using the Normalization Form Canonical Composition (NFC)", UAX #15 section 12.1). It is not a
  compatibility form (NFKC or NFKD, which the older SP 800-63-3 allowed): a composed and a decomposed "č" are one
  password, while a ligature or a full-width letter stays itself.
  - The stabilized-strings process refuses a code point that the tables' Unicode version (the pinned `x/text`'s,
    17.0.0) leaves unassigned, noncharacters included: a later version could normalize it differently and lock the
    password out. A newer version only assigns more, and NFC is stable for assigned code points, so an `x/text`
    update keeps every hash verifying.
  - x/text's NFC follows the Stream-Safe Text Format: after 30 combining marks (non-starters) in a row it inserts a
    U+034F, which would keep canonically equivalent spellings apart. So a password with such a run is refused too:
    every accepted one is in true NFC.
  - `hash-password` refuses such a password or invalid UTF-8 (exit 1, a fixed message); at login it fails like a
    wrong one.
  - Lengths count code points of the NFC form (NIST counts each code point as one character): 15 to 1,024 for
    `hash-password`. At login only the maximum applies, since a hash from another tool may be shorter. Input over
    16 KiB is refused unread: 16 bytes a character holds every spelling of a 1,024-character password, which a test
    checks against every assigned character's decomposition.
  - A hash made by another tool verifies only if it was made from the NFC form, which every ASCII password is.
  - Besides `domain/keys` and `domain/search`, only `domain/password` may import `x/text/unicode/norm` (ADR-0010's
    lint).
- **Configuration:** `CASSETTA_ADMIN_PASSWORD_HASH` is required; `serve` refuses to start without it or when it isn't
  an argon2id PHC string within bounds: memory 19 MiB (OWASP's minimum) to 1 GiB, 1 to 10 passes, 1 to 16 lanes, a
  salt and a key of 16 to 64 bytes. A hash from another tool within these bounds is accepted.
- **Verification** recomputes the key with the hash's own parameters and compares it with
  `crypto/subtle.ConstantTimeCompare`. At most 2 verifications run at once (each takes 64 MiB); a login that waits
  more than 10 s for a slot gets the generic 503. Wrong password, an empty or over-long one, one that can't be
  normalized and a malformed stored hash all give the same 401. (Invalid UTF-8 or an escaped lone surrogate never
  reaches the login: the API refuses such a JSON body with 400 first.)
- **Sessions:** a token is 32 bytes from `crypto/rand`, sent as unpadded base64url; the database stores only its
  SHA-256. A session ends after 7 days without a request (idle) or 30 days after login (absolute), whichever comes
  first; `last_seen_at` is written at most once a minute and a failed write doesn't fail the request. Login always
  issues a new token and deletes the session of the token it was sent with (no fixation). Logout deletes the row and
  clears the cookie. Expired rows are deleted at every login and when their token is presented.
- **Cookie:** `__Host-cassetta_session` with `Secure; HttpOnly; SameSite=Strict; Path=/`, no `Domain`, `Max-Age` up
  to the absolute expiry. With secure cookies off (plain HTTP on a trusted network) the `__Host-` prefix can't be
  used and the name is `cassetta_session`.
- **Password change ends every session:** a SHA-256 fingerprint of the configured PHC string is stored in the
  setting `admin_credential`; at startup a different (or absent) fingerprint deletes every session, so replacing a
  leaked password also ends the sessions opened with it. The fingerprint can't be used to log in or to test
  password guesses: the salt and key inside the PHC string are not recoverable from it.
- **CSRF:** every `POST`, `PUT`, `PATCH` and `DELETE` of an API operation needs the header `X-Cassetta-CSRF: 1` and
  must pass `net/http.CrossOriginProtection` (`Sec-Fetch-Site` `same-origin` or `none`; without it, an `Origin`
  whose host is the request's `Host`); otherwise 403. The check runs before the session lookup and before the body is
  read. The server sends no CORS headers. A reverse proxy must keep the `Host` header for browsers that send no
  `Sec-Fetch-Site`.
- **Login rate limit:** per client, an IPv4 address or an IPv6 /64. Every attempt counts as a failure until it
  succeeds, so parallel guesses count too; from the 5th attempt on, the next one must wait 1 s, doubling per attempt,
  at most 15 minutes. While a client waits, its attempts get 429 with `Retry-After` and no password is checked. A
  success clears the client's count; a client is forgotten 24 hours after its last attempt; at most 10,000 clients
  are tracked (the least recently seen is dropped). There is no account lockout: it would let anyone lock the admin
  out. Behind a reverse proxy, `CASSETTA_TRUSTED_PROXIES` must name it, or every client shares the proxy's limit.
- **Accepted risk: one verification queue for all clients** (owner decision, 2026-12-07). The 2 verification slots
  are shared, so a flood of logins from many rate-limit keys (an IPv6 /48 holds 65,536 /64s, each with its free
  attempts, and past 10,000 tracked clients each is forgotten before it returns) can make the admin's own login
  wait over 10 s and get 503 while the flood lasts. Existing sessions keep working and nothing is locked. The
  mitigation is rate limiting of `POST /api/session` at the reverse proxy; no slot is reserved in the server.
- **Client IP:** the peer address; only when the peer is in `CASSETTA_TRUSTED_PROXIES`, the rightmost
  `X-Forwarded-For` entry that is not a trusted proxy (all `X-Forwarded-For` headers in order). A malformed entry ends
  the walk at the last trusted hop. Addresses are compared unmapped, so an IPv4-mapped IPv6 prefix in the variable
  (`::ffff:10.0.0.0/104`) would match nothing: `serve` refuses it at startup and says to write the IPv4 form (2026-12-23).
- **Roles in the API:** the spec's top-level `security` is the admin session, so an operation that declares nothing is
  admin-only. A public operation declares `security: []`; one that serves guests and the admin differently declares
  `[{}, {session: []}]`. The API refuses an admin-only operation without a valid session with 401 before validating
  the request, and every `/api/` path that is not a spec operation is 404, so a route registered outside the spec
  can't skip the check. Services check the role again (`domain/access`). A test generated from the spec sends every
  admin-only operation as a guest (no cookie, a malformed one, an expired session) and expects 401, and every
  mutation without the CSRF header expects 403; a spec lint test lists the public and mixed operations by name.
- **First-run setup** (the ListenBrainz username) is admin-only, so no visitor can claim a fresh installation; the
  account is created only when none is current (the partial unique index makes concurrent setups give one 201 and
  409s).
- **Logs:** a failed or rate-limited login is logged without the client address or anything submitted; a success is
  logged without the token.

## Amendment (2026-12-13): guest access, enforced and exposed

Owner decisions on PR #11 (M8a review); the rules themselves are in ADR-0014's and ADR-0012's amendments of the
same day.

- **Enforced in the services:** `services/period` decides every guest-access rule: the timeframe kinds
  (`guest_timeframes`), that a guest's custom range is whole calendar months, and the heatmap and streak dates (`guest_heatmap`).
  Each statistic asks it before it reads anything; a refusal is 403; an unset or malformed setting fails closed
  (500), never shows the statistic.
- **Exposed to the frontend:** `GET /api/viewer` (security `[{}, {session: []}]`) answers what the current viewer
  may use: the kinds, the heatmap, and whether a custom range must be whole calendar months. The frontend builds its controls from it
  and never reads `GET /api/settings` as a guest; the server's checks stay the authority.
- **One write:** `PUT /api/settings/guest-access` sets the kinds and the heatmap together in one transaction
  (admin only, like every settings write).

## Amendment (2026-12-14): the top-list cap

Owner decisions in the review of PR #12; the rules are in ADR-0012's and ADR-0014's amendments of the same day.

- **Enforced in the services:** `services/period` decides a viewer's top-list cap (the admin: none; a guest: 10, or
  25 with `guest_show_more`), and every top-list operation clips its window to it before it reads anything. Like the
  other guest settings, an unset or malformed `guest_show_more` fails closed (500).
- **Exposed:** `GET /api/viewer` gains `topListLimit`, the most entries per top list the viewer gets (the spec's
  `limit` maximum for the admin), so the frontend offers "Show more" only when it works.
- **One write:** `PUT /api/settings/guest-access` sets the periods, the heatmap and show more together
  (`{timeframes, heatmap, showMore}`) in one transaction.

## Amendment (2026-12-23): a queued login at a shutdown

Owner decision from the review of `fix/http-core`. A login may wait up to 10 s for a verification slot, longer than the
server's 8 s shutdown. So one still waiting when the server is told to stop gets the generic 503 at once, as a full
queue's does; a verification that already runs finishes, and its login gets its answer.

## Amendment (2026-12-23): the wait for the database's writer

Owner decision for `fix/startup-config`. The database has one writer (ADR-0003), and a long transaction (an import batch, a
timezone rebuild) can hold it for many seconds. A sign-out waited for it without a limit, also a guest's with a made-up
cookie, and so did a sign-in's session writes; at a shutdown that used up the server's 8 s.

- **30 s, then the generic 503:** the limit for a sign-out, and for a sign-in's new session. Import
  batches hold the writer for 13 to 17 s (measured), so 10 s would fail normal sign-ins during an import. 30 s stays under
  the server's 60 s to answer, after which the answer is lost anyway, also after the longest wait for a verification slot.
- **At a shutdown, the 503 at once** for a request that waits then. One that comes to its write only after the stop, such as a
  login whose verification was running, may take up to 1 s: with a free writer it gets its answer, as the amendment above
  says.
- **The limits bound the wait, not the write.** Once a request has the writer, its short transaction runs to its end, so
  a 503 always means that nothing was stored.
- **A write lock held by another process** (an operator's `sqlite3`) ends the wait sooner: SQLite gives up after its
  `busy_timeout` of 5 s, and the request gets the same 503. The limits above end that wait too.
- **A sign-in replaces the session it came with in one transaction:** the previous session is deleted and the new one stored,
  or neither. If the delete fails, the sign-in is refused, so it never leaves an old session of this browser that still
  counts next to the new one; a sign-in that fails ends no session.
- **Clearing the expired sessions away is housekeeping:** they no longer count. A sign-in does it in a transaction of its own,
  after its new session is stored, and waits for the writer at most 1 s. A failure is only logged as a warning, never fails
  the sign-in, and is left to the next one (owner, 2026-12-23).
- **After a 503 to a sign-out** the session still counts and the cookie stays, so the web app says that the sign-out failed.
- **A cookie that names no session, or an expired one:** the sign-out looks it up on the read pool and doesn't wait for the
  writer. As on every request with an expired session's cookie, deleting that row is tried for at most 1 s.
- **The saves of the sync schedule and the guest access** wait the same way, with the same two limits. First-run setup keeps
  its wait without a limit: before it there is no account, so no long job.
- **The wait for a verification slot keeps its 10 s:** it is another resource. All these waits use one helper,
  `internal/services/boundwait`.

## Amendment (2026-12-23): accepted limits of the sign-in limiter

Two findings of the M4 review, both at confidence 30, are accepted as limits (owner, 2026-12-23). `SECURITY.md` lists them
with the other accepted limits once it exists (R1).

- **A full client table is scanned.** While 10,000 clients are tracked, the first attempt of a new one looks through all of
  them, under the limiter's lock, for the one to drop. Accepted because the cost is negligible: about 50 to 100 µs of CPU
  (the review's estimate), bounded by the table's size, and no answer is wrong.
- **The 24 hours count from the last admitted attempt.** A refused attempt doesn't extend them, so a client that kept trying
  is forgotten up to 15 minutes (the longest wait) earlier than 24 hours after its last try. Accepted because an attacker
  gains nothing real: a fresh start after a day of waiting.

## Amendment (2026-12-25): sessions survive a restore

Owner decision for M9 (ADR-0019). A backup holds no session. A restore keeps the sessions the server has at that moment: they are carried over in the
swap, so one signed out before it stays signed out. The admin is the same person before and after, since the password comes from the environment, and the
page that started the restore can show how it ended. To end every session, change the password.

## Amendment (2026-12-25): guest access to Rewind

For M10 (ADR-0034). `services/period` decides Rewind's guest rules too: which period a guest may open, how exact a date may be, "Single days" and "Listening
habits". Each fails closed. `PUT /api/settings/guest-access` sets `guest_rewind` in the same write as the other guest settings, and `GET /api/viewer` answers which
kinds of Rewind the viewer may open and from which period on. A guest who may open only Rewind counts as one who may see statistics, so they get covers.

## Amendment (2026-12-27): the cards of Rewind

`PUT /api/settings/rewind-cards` (ADR-0033) is for the admin only, needs the CSRF header like every change, and waits for the database's writer as the other settings do. `services/period`
reads the setting for each request of a Rewind and fails closed, for the admin too.

## Amendment (2026-12-29): no calendar periods for guests

`services/period` refuses a guest every calendar kind of the statistics API, whatever `guest_timeframes` holds, and `GET /api/viewer` doesn't name one to a guest. `PUT
/api/settings/guest-access` takes only the overview's kinds, and answers another one with 400. The reasons, and what happens to stored values, are in ADR-0014's amendment of the same day.

## Amendment (2026-12-29): the password in the database

Owner decisions for v0.7.0 ([#154](https://github.com/tilnp/cassetta/issues/154)). Installing began with making a hash and putting it, full of `$` signs, into a variable. Now the admin sets
the password in the browser, and it is stored in the database only. This replaces "Configuration" and "Password change ends every session" of the amendment for M4, `cassetta hash-password`,
and the reason the amendment on restores gives for keeping the sessions.

**Where it is.** The PHC string is the setting `admin_password_hash`. Its fingerprint stays in `admin_credential`, always written in the same transaction. The server reads the hash at every
sign-in and never keeps it, so a new password counts at once. `CASSETTA_ADMIN_PASSWORD_HASH` and its `_FILE` form are no settings any more.

**At the start.** An installation is new when it has no account, no `admin_credential` (every start with a password has written it since 0.1) and no stored hash.

| Stored hash | New | What happens |
|---|---|---|
| valid | – | It counts |
| none | yes | The first-run setup is open |
| none | no | If the hash in `CASSETTA_ADMIN_PASSWORD_HASH` (or `_FILE`) is the one `admin_credential` was made from, it is stored once and the sessions stay: the upgrade from 0.6. Else `serve` refuses to start |
| damaged | – | `serve` refuses to start; a damaged hash is never treated as none, and the variable isn't used instead |

- A variable that is still set gives a warning that it can be removed. Only the upgrade reads its value, so an invalid or unreadable one can't stop a start that doesn't need it. v1.0.0 can
  remove this step.
- The refusal says what is wrong and names `docker run … set-password` on the same volume, since `docker exec` needs a running container. It changes no session and no setting, and never opens
  the setup: an installation with data can't be claimed because its password got lost.
- An empty data directory is a new installation, whatever the reason. A volume that isn't mounted therefore opens a setup, on an empty database that exposes nothing.

**The setup code.** On a new installation `serve` makes a code of 120 random bits and logs it once, as soon as it listens, whatever the log level (ADR-0020). It is written as 24 characters in
six groups of four; case, spaces and dashes don't matter, and an O counts as 0, an I or an L as 1, since no code has these letters. It exists only in memory, works once, has no expiry,
and a restart makes another one. Reading the log is the proof that somebody runs the server.

**`POST /api/setup/password`** is public: it takes the code and the password, stores the hash and signs this browser in. It passes the same checks as the sign-in (CSRF header, origin, body size).

1. Once the setup is closed, every request gets 409, whatever its code.
2. A wrong code gets 401 and is limited like a wrong password, by a limiter of its own, so that wrong codes don't slow sign-ins down. The right code is accepted even while a client waits: 120
   bits can't be guessed, and nobody can lock the admin out.
3. The password must have 15 to 1,024 code points of its NFC form. A 400 keeps the code valid.
4. The hash is made in one of the two verification slots, only after the right code.
5. One transaction checks again that the installation is new and stores the hash, its fingerprint and the session, or nothing. Of several requests at once, one succeeds and the others get 409. The
   code is spent only when this has committed.

**First-run setup, the rest of it.** The ListenBrainz username or a backup comes after the password and stays admin-only. If the browser is closed in between, the next visit leads to the sign-in and
then on: a stored password closes this first step for good, also after a restart. Until a password is set, every address of the web app leads to the setup page.

**`cassetta set-password`** changes the password, and is the way back from a forgotten or damaged one. It reads the password as `hash-password` did (standard input, twice and without echo on a
terminal, never an argument).

- It takes the job lock first (ADR-0017), for up to 30 s, and gives up when a job holds it. A restore carries the live password into the database that replaces everything; a password stored by another
  process in between would be lost.
- One transaction stores the hash and its fingerprint and deletes every session, so everybody is signed out at once, without a restart.
- It works beside a running server and on the volume of a stopped one. It creates and migrates no database.

**Sessions belong to a password.** Storing a sign-in's session checks in its transaction that the stored hash is still the one that was verified: a sign-in with the old password that was under way
during a change gets the 401. At the start, sessions whose fingerprint isn't the stored hash's end; that happens after a start of 0.6 on the same database.

**A restore keeps the live password** as it keeps the sessions: the swap carries the hash over. Putting `before-restore.db` back by hand brings back the password and the sessions of that time.

**Where the hash can be read.** In the database's files (`cassetta.db`, its write-ahead log, `before-restore.db`, a restore's working files) and in every copy of them, which until 0.6 held only the
fingerprint. So `serve` creates them with mode 0600 and changes existing ones, and `set-password` changes the database's before it stores the hash. Where the file system can't do that, they warn and go on. The hash is never in a backup (ADR-0019), an answer or a log.

## Amendment (2026-12-30): changing the password in Settings

Owner decisions for v0.7.0 ([#178](https://github.com/tilnp/cassetta/issues/178)). The admin changes the password on Settings › Account with the current one and the new one. `cassetta set-password`
stays the way back from a forgotten or damaged password, since it doesn't ask for the current one.

**`PUT /api/settings/password`** is for the admin only and needs the CSRF header and the origin check like every change. In this order:

1. The new password must keep the rules of the first one (`domain/password.Check`). A 400 at `/newPassword` for that costs no attempt.
2. The current password is checked as at a sign-in: by the same limiter, so wrong ones here and there count together and a client that must wait gets 429, and in one of the two verification slots. A stolen session
   therefore guesses at the password no faster than a visitor does.
3. The new password must be another one than the current one, compared in NFC: else a 400 at `/newPassword`, rule `samePassword`. It is hashed in the slot that the check has already.
4. One transaction checks that the session of this request still exists and that the stored hash is still the one that was verified. Then it stores the new hash and its fingerprint, deletes every session and stores a new
   one, whose cookie the answer sets. The old cookie stops working everywhere, in this browser too.

**A wrong current password is a 400** at `/currentPassword`, rule `wrongPassword`, not the 401 of a failed sign-in. To the web app a 401 on an admin's page means that the session has ended: it asks the server for the session,
and shows the sign-in if it is gone. Here the session is good and one field is wrong, which is what a 400 says (ADR-0025). A 403 would say that the admin may not do this, and is already the answer to a missing CSRF header.
Nothing is told that a sign-in doesn't tell: everything that makes a sign-in fail, a damaged stored hash included, is this one answer.

**A session that ended meanwhile is a 401.** Another change, `set-password` or a sign-out was faster. So of two changes at once one succeeds, and the other one gets the 401. It sets no cookie, since the browser may have a newer one by then.

**After an error nothing has changed:** the old password counts and every session goes on. The wait for the database's writer has the limits of a sign-in's (30 s, at a shutdown at once), then the 503.
An answer that gets lost, on its way or behind a reverse proxy, is the exception: the password may be changed then, and the web app says so.

**The browser's other tabs** share the cookie, but from the commit until the answer has brought the new one they are answered as guests. So the tab that changes the password tells them before and after, whether the change succeeded or not. In between, for at most
a minute, a tab doesn't take a guest's answer to its session check for the end of the session. Afterwards it asks again for what it shows, and keeps the page and what was typed into it. The server's checks don't change.

**It takes no job lock.** A restore reads the live password while it holds the database's writer and keeps it until the swap has ended, so a change in the same process comes before that and is carried over, or after it.
`set-password` needs the lock because it is another process.
