# Problem types

Most error responses are RFC 9457 problems of type `about:blank`: the status says what happened, and the title and
detail are the status's generic ones (ADR-0025). A problem that a client can act on has a type of its own, listed
here. Its URI is this page with the type as the fragment, e.g.
`https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#username-mismatch`. Its title and detail are fixed
too: they never quote a submitted value.

A typed problem keeps everything a problem of its status has, such as the `errors` list of a 400.

## username-mismatch

| Field | Value |
|---|---|
| Status | 400 |
| Title | Username mismatch |
| Detail | The file is of another ListenBrainz user than the account's. Upload it again with confirmUsernameMismatch=true to use it anyway. |
| `errors` | `confirmUsernameMismatch`, rule `usernameMismatch` |
| Returned by | `POST /api/imports` (`startImport`), `POST /api/restore` (`startRestore`) |

The export's `user.json`, or the backup's account, names another ListenBrainz user than the current account's (compared
without case). Nothing is changed and nothing is left behind. The same upload with the query
`confirmUsernameMismatch=true` imports the export's listens into the current account (ADR-0006, ADR-0016), or replaces
the account with the backup's, like everything else (ADR-0019).

## backup-too-new

| Field | Value |
|---|---|
| Status | 400 |
| Title | Backup too new |
| Detail | The backup was made by a newer version of Cassetta. Nothing was changed; update Cassetta, then restore the backup. |
| `errors` | the body (`""`), rule `version` |
| Returned by | `POST /api/restore` (`startRestore`) |

The backup's format version is higher than the highest this version of Cassetta reads (ADR-0019). Older formats are
converted.

## not-enough-space

| Field | Value |
|---|---|
| Status | 409 |
| Title | Not enough disk space |
| Detail | The disk has too little free space for the restore. Nothing was changed; free some space, then try again. |
| Returned by | `POST /api/restore` (`startRestore`) |

During a restore the disk holds the new database, a copy of the replaced one and SQLite's write-ahead log next to the
live database: up to four times the database's size must be free ([docs/deploy.md](../deploy.md#restoring-a-backup)). The restore checks that before it starts
and again, exactly, before it replaces anything.

## job-running

| Field | Value |
|---|---|
| Status | 409 |
| Title | Another job is running |
| Detail | An upload, an import, a restore, a sync, a timezone change or the work after a start is running. Try again when it ends. |
| Returned by | `POST /api/imports` (`startImport`), `POST /api/syncs` (`startSync`), `PUT /api/settings/timezone` (`setTimezone`), `POST /api/restore` (`startRestore`) |

One job runs at a time (ADR-0017), and one upload is received at a time (ADR-0018), an export's or a backup's. After a start,
Cassetta may hold the lock for a moment to finish what the last run left (names to recount, covers, the timezone rules).
Nothing was started, and the request doesn't count against the sync's rate limit, nor the upload's.

## setup-required

| Field | Value |
|---|---|
| Status | 409 |
| Title | Setup required |
| Detail | No ListenBrainz account is set up yet. Finish the setup first. |
| Returned by | `POST /api/imports` (`startImport`), `POST /api/syncs` (`startSync`), `GET /api/backup` (`getBackup`) |

There is no account to import into, to sync or to back up: `POST /api/setup` names it. Trying again before that doesn't help.

## account-changed

| Field | Value |
|---|---|
| Status | 409 |
| Title | Account changed |
| Detail | The ListenBrainz account changed during the upload. Nothing else was changed; upload the file again. |
| Returned by | `POST /api/imports` (`startImport`), `POST /api/restore` (`startRestore`) |

The upload was checked against the account that was current when it began (ADR-0018, ADR-0019), so it isn't used with
another one. The same upload is checked against the new account.
