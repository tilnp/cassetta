# Changelog

What changes for the people who run or use Cassetta. The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Album covers in the top lists, from the Cover Art Archive. **After the update your server also connects to `coverartarchive.org` and `archive.org`**, and
  uses up to 512 MiB in `/data/cache/art`. Visitors' browsers never contact the archive. Settings › Cover art turns covers off
  ([what is sent](docs/usage.md#cover-art)).
- `cassetta rotate-art-key` makes every address of a cover given out so far invalid.
- The API's top lists have the addresses of each entry's cover, and `GET /api/art/{kind}/{id}` answers them.

### Changed

- The database's schema changes with this version. [Copy the database first](docs/deploy.md#upgrading): the version before can't use it afterwards. Covers of
  the listens you have appear without a new import.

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

[Unreleased]: https://github.com/tilnp/cassetta/compare/v0.1.0...main
[0.1.0]: https://github.com/tilnp/cassetta/releases/tag/v0.1.0
