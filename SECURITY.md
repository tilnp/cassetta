# Security

## Reporting a weakness

**Please don't open an issue or a pull request for it.** Report it privately: on the repository's
[Security page](https://github.com/tilnp/cassetta/security), choose "Report a vulnerability". Only the maintainer sees the report.

Say what an attacker can do, who they have to be (a visitor, or the signed-in admin), the version, and how to reproduce it. Please test only on
your own installation. Cassetta is a spare-time project of one person: expect an answer within a week or two, not hours. You will be named in the
advisory if you like.

## Supported versions

Only the newest release gets fixes. They come as a new version: older ones get no patches.

## What counts

In scope is whatever lets somebody get more than they should have, for example:

- a visitor sees or does something that only the admin may, or that guest access has turned off
- an artist the admin has hidden shows up for a guest
- a crafted export, backup, request or ListenBrainz answer runs code, reads or writes files, or takes the server down
- a secret, a password or personal data ends up in a log or an error message
- Cassetta can be made to connect to anything but ListenBrainz and the Cover Art Archive (`coverartarchive.org`, `archive.org` and its subdomains)
- a cover, or anything else that is stored, is run or shown as something other than a picture

Out of scope: what the admin can do to their own server, a proxy or host that is set up against [docs/deploy.md](docs/deploy.md), plain HTTP after turning
off secure cookies, floods that a rate limit at the proxy stops, and scanner reports without a way to exploit them.

How Cassetta protects itself is in [ADR-0015](docs/adr/0015-auth-and-roles.md) (sign-in), [ADR-0018](docs/adr/0018-file-import-safety.md) (uploads), [ADR-0019](docs/adr/0019-backup-format.md) (backups), [ADR-0035](docs/adr/0035-themes.md) (theme files),
[ADR-0022](docs/adr/0022-cover-art.md) (covers) and [ADR-0020](docs/adr/0020-security-baseline.md) (everything else).

## Known limits

These are decisions, not oversights. A report about one of them is welcome if it shows that the effect is worse than described.

- **Guests can work out single days.** The periods guests may see overlap, and comparing them reveals more than each shows alone. Turning off Day
  doesn't change that. Whoever needs single days to stay private turns off guest access ([ADR-0012](docs/adr/0012-hidden-vs-excluded.md)).
- **Guests can work out when your history begins,** from the average daily plays of all time ([ADR-0012](docs/adr/0012-hidden-vs-excluded.md)).
- **Rewind's cards use listens from outside the periods guests may open:** when an artist was first heard, how long it was away, which play was the 10,000th. A
  comparison with the previous period says something about that one too ([ADR-0034](docs/adr/0034-rewind-for-guests.md)).
- **Rewind's limits don't apply to a custom range.** If you allow guests custom ranges (off by default), they can ask for any whole calendar months, however far back, also ones that
  are closed to them in Rewind ([ADR-0014](docs/adr/0014-time-and-timeframes.md)).
- **Rewind names the week that is still running** to guests who may open weeks, or else the month, if they may open months. On its first day that is the exact day, and in the days
  after it one of a few. Where weeks are open to guests, this can also narrow a date down to one day in other ways: the date in that week, another date in the same month, a missing
  date, or, for a comeback, the day the artist was last heard. If single days must stay private, close Rewind to guests ([ADR-0034](docs/adr/0034-rewind-for-guests.md)).
- **Hiding an artist is best effort for malformed titles.** The usual ways to write "feat." are recognised everywhere; a broken one can leave the name in a
  title ([ADR-0010](docs/adr/0010-folding-and-title-keys.md)).
- **A visible cover can name a hidden artist,** if the name is printed on it. The cover of a hidden album, or of an album by a hidden artist, is never sent to a
  guest ([ADR-0012](docs/adr/0012-hidden-vs-excluded.md)).
- **A backup isn't encrypted or signed.** It holds the username and the whole listening history, but nothing to sign in with. Its checksums find damage, not
  a file somebody changed on purpose; a restore checks everything in it like any other upload ([ADR-0019](docs/adr/0019-backup-format.md)).
- **A browser keeps a cover for up to a day,** also when its album is hidden meanwhile ([ADR-0022](docs/adr/0022-cover-art.md)).
- **Whoever can read the log of a new installation can set it up.** Until the first password is set, the setup code is in the container's log, on purpose: reading the log shows
  who runs the server. The code works once and only until the next restart, and wrong ones are slowed down like wrong passwords ([ADR-0015](docs/adr/0015-auth-and-roles.md)).
- **All sign-ins share one queue** for checking passwords. A flood of them can delay the admin's own sign-in, or a change of the password in Settings, never a session that exists.
  [Limit sign-ins at the proxy](docs/deploy.md#limit-sign-in-attempts-at-the-proxy) ([ADR-0015](docs/adr/0015-auth-and-roles.md)).
- **The sign-in limiter's memory is bounded.** It keeps track of a limited number of clients, and forgets each one after a day
  ([ADR-0015](docs/adr/0015-auth-and-roles.md)).
- **Pages of one top list are separate reads** of the database. The cap on a guest's lists bounds their number
  ([ADR-0013](docs/adr/0013-stats-without-counters.md)).
