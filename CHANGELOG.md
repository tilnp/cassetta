# Changelog

What changes for the people who run or use Cassetta. The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

The first version, not released yet.

### Added

- Import of a ListenBrainz export, as often as you like: only new listens are added, and a report says what was rejected and why.
- Sync with ListenBrainz: on a schedule, by hand, or in full to follow deletions there.
- The overview: totals, streaks, an activity heatmap, and top artists, albums and tracks for the last day, week, month or year, all time or a
  custom range.
- Songs counted across their releases, and plays counted for every credited artist.
- Sign-in for one admin. Guests see what the admin allows: which periods, the heatmap, how long the top lists are.
- Light and dark theme, and a layout for phones.
- One Docker image, with health checks and `cassetta check` for the database.
- Guides for [using](docs/usage.md) and [running](docs/deploy.md) Cassetta.

[Unreleased]: https://github.com/tilnp/cassetta/commits/main
