# Changelog

What changes for the people who run or use Cassetta. The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

Backups, made while Cassetta runs.

### Added

- **Backups:** Settings › Data › Download a backup, or `docker exec cassetta /cassetta backup > cassetta-backup.zip`, also
  [every night](docs/deploy.md#a-backup-every-night). It holds your listens, settings and sync history, but no password and no session. Keep it private.
- **Restoring:** in Settings › Data, or on the setup page of an empty installation. It replaces everything, and only once the whole backup has been checked. The
  replaced database stays on the volume as `before-restore.db`, so that a restore can be [undone](docs/deploy.md#undoing-a-restore).
  - **Disk space:** a restore needs up to four times the database's size free, or it is refused ([more](docs/deploy.md#restoring-a-backup)).
- A backup is also a way [back to an older version](docs/deploy.md#going-back-to-an-older-version), as long as that is this one or newer. Going back to
  0.2 still needs a copy of the database.

### Changed

- When an upload or a sync is refused because another job runs, the message now names every kind of job that can be the reason.

## [0.2.0] - 2026-12-25

Album covers in the top lists.

**Before you upgrade from 0.1:**

- **Copy the database first** ([how](docs/deploy.md#upgrading)). 0.2.0 migrates it to a new schema when it first starts. After that, 0.1.0 refuses to start on
  it, so the copy is the only way [back to 0.1.0](docs/deploy.md#going-back-to-an-older-version).
- **Change the image's tag** from `0.1` to `0.2`, in your `docker` commands or in `compose.yaml`. The tag `0.1` stays with the old version.
- **Your server connects to a new service,** the Cover Art Archive. If you don't want that, see below.

### Added

- Album covers in the top lists, from the [Cover Art Archive](https://coverartarchive.org). Covers of the listens you already have appear without a new import.
  - **New outgoing connections:** your server connects over HTTPS to `coverartarchive.org`, `archive.org` and subdomains of `archive.org`. It sends a release's
    MusicBrainz ID and Cassetta's name and version, nothing else. Visitors' browsers never contact the archive.
  - **To switch covers off,** sign in and use Settings › Cover art. They are on by default. Once they are off, nothing is sent and everyone sees initials
    ([more](docs/usage.md#cover-art)). To keep the first request from being sent at all, block these hosts in your firewall before the upgrade: everything else
    still works.
  - **Disk space:** up to 512 MiB in `/data/cache/art`.
- `cassetta rotate-art-key` makes every address of a cover given out so far invalid.
- The API's top lists have the addresses of each entry's cover, and `GET /api/art/{kind}/{id}` answers them.

### Fixed

- What another server sends without being asked no longer gets into the log. When ListenBrainz sent something on a connection that was not in use, the
  start of it was logged. Now the log only says that it happened.

## [0.1.0] - 2026-12-24

The first release.

### Added

- Import of a ListenBrainz export, as often as you like: only new listens are added, and a report says what was rejected and why.
- Sync with ListenBrainz: on a schedule, by hand, or in full to follow deletions there.
- The overview: totals, streaks, an activity heatmap, and top artists, albums and tracks for the last day, week, month or year, all time or a
  custom range.
- Songs counted across their releases, and plays counted for every credited artist.
- Sign-in for one admin. Guests see what the admin allows: which periods, the heatmap, how long the top lists are.
- Light and dark theme, and a layout for phones.
- One Docker image for amd64 and arm64, with health checks and `cassetta check` for the database.
- Guides for [using](docs/usage.md) and [running](docs/deploy.md) Cassetta.

[Unreleased]: https://github.com/tilnp/cassetta/compare/v0.2.0...main
[0.2.0]: https://github.com/tilnp/cassetta/releases/tag/v0.2.0
[0.1.0]: https://github.com/tilnp/cassetta/releases/tag/v0.1.0
