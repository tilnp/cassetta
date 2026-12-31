# Architecture decision records

One file per decision: `NNNN-title.md`, from [the template](0000-template.md). Superseded and parked records stay, marked as
such. [CLAUDE.md](../../CLAUDE.md) keeps a one-line digest of each.

| # | Decision | Status |
|---|---|---|
| [0001](0001-record-architecture-decisions.md) | Record architecture decisions | Accepted |
| [0002](0002-go-backend-three-layers.md) | Go backend in three layers | Accepted |
| [0003](0003-sqlite-goose-sqlc.md) | SQLite with goose migrations and sqlc | Accepted (amended: replacing the database, reading it only) |
| [0004](0004-openapi-spec-first-problem-json.md) | OpenAPI spec first, RFC 9457 errors | Accepted |
| [0005](0005-frontend-stack-and-view-states.md) | Frontend stack and view-state model | Accepted (amended: own bar charts; themes; unsaved changes and the router) |
| [0006](0006-listen-identity.md) | Listen identity | Accepted (amended after the export scan) |
| [0007](0007-entities-and-match-keys.md) | Entities and match keys | Accepted |
| [0008](0008-artist-credits.md) | Artist credits | Accepted (amended after the export scan; feat. parts in artist names) |
| [0009](0009-track-and-release-identity.md) | Track and release identity | Accepted (amended: album artist of a multi-artist string) |
| [0010](0010-folding-and-title-keys.md) | Folding and title keys (key version 1) | Accepted (amended: more edition, EP and bonus tags; long runs of combining marks; dashes after leading feat. parts; every feat. fix in the shared parser; how a key change reaches a database) |
| [0011](0011-staged-edits.md) | Staged edits, Apply is final | Parked, not built |
| [0012](0012-hidden-vs-excluded.md) | Hidden vs excluded | Accepted (amended: guests, credits, where statistics show, single days, cover art, Rewind; no calendar periods for guests; About, the username) |
| [0013](0013-stats-without-counters.md) | Stats without counters | Accepted (amended after the M0 benchmark; limits on a request; Rewind) |
| [0014](0014-time-and-timeframes.md) | Time and timeframes | Accepted (amended: zone rules; timeframe kinds for guests; Rewind's periods; no calendar periods for guests; the same timezone again) |
| [0015](0015-auth-and-roles.md) | Authentication and roles | Accepted (amended: M4 parameters; password NFC; shared verification queue; a queued login at a shutdown; the wait for the writer; accepted limits of the limiter; a restore keeps the sessions; guest access to Rewind; the cards of Rewind; the password in the database, set with a code from the log; changing it in Settings) |
| [0016](0016-lb-account-and-user-change.md) | ListenBrainz account and user change | Accepted (amended: the user change is planned for v1.0.0; another user's backup) |
| [0017](0017-sync.md) | Sync with ListenBrainz | Accepted (amended: the implementation; one undecodable listen; the follow-up work and the outcome; the account read under the job lock; an answer that isn't listens) |
| [0018](0018-file-import-safety.md) | File import safety | Accepted (amended: defaults checked; the implementation and review decisions; the outcome and `ANALYZE`; the guard shared with a restore) |
| [0019](0019-backup-format.md) | Backup format | Accepted (amended: no covers and no cover key; the design for M9; format versions 2, 3 and 4; the password stays out) |
| [0020](0020-security-baseline.md) | Security baseline | Accepted (amended: outbound HTTP, the e2e fake; request bodies, request targets, the logged method; cover art; the setup code in the log; themes) |
| [0021](0021-health-checks.md) | Health checks | Accepted |
| [0022](0022-cover-art.md) | Cover art | Accepted (amended: the design for M12) |
| [0023](0023-testing-and-definition-of-done.md) | Testing and the definition of done | Accepted (amended: the gate enforced; cfcheck; the gate on a clean checkout; when a re-review is needed; findings become issues; Firefox and WebKit; CI; its parts) |
| [0024](0024-config.md) | Configuration | Accepted (amended: the password is no configuration) |
| [0025](0025-error-handling-and-disclosure.md) | Error handling and disclosure | Accepted (amended: client hang-ups; a 400 lists at most 100 failures; problem types of their own) |
| [0026](0026-repo-and-workflow.md) | Repository and workflow | Accepted (amended: rebase merge; tracking in GitHub issues; a draft PR to show CI green; the plan by version, outside the repository) |
| [0027](0027-search.md) | Search | Parked, not built |
| [0028](0028-edits-survive-rebuilds.md) | The catalog is derived from the listens | Accepted (amended: cover art; a restore derives again; edits and the rebuild command parked) |
| [0029](0029-refuse-a-newer-schema.md) | Refuse a database with a newer schema | Accepted (amended: the way back with a backup; from 0.4 back to 0.3, from 0.5 to 0.4, from 0.6 to 0.5, and from 0.7 to 0.6; themes) |
| [0030](0030-pwa-app-shell-only.md) | The service worker caches the app shell only | Accepted (not implemented: planned for v0.7.0; amended: themes) |
| [0031](0031-license-and-third-party-notices.md) | MIT license and third-party notices | Accepted |
| [0032](0032-releases-and-ci.md) | Releases, CI and their supply chain | Accepted (amended: the checks run in parts; the notes on the About page) |
| [0033](0033-rewind-computation.md) | Rewind: its periods and how it is computed | Accepted (amended: the admin chooses the cards) |
| [0034](0034-rewind-for-guests.md) | What guests see in Rewind | Accepted (amended: the admin chooses the cards; the running week or month; no calendar periods in the statistics API) |
| [0035](0035-themes.md) | Themes | Accepted |
| [0036](0036-keyboard-shortcuts.md) | Keyboard shortcuts | Accepted (amended: other keys for Rewind's kinds and the sections of Settings) |
