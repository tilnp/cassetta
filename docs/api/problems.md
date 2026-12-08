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
| Detail | The export is of another ListenBrainz user than the account's. Upload it again with confirmUsernameMismatch=true to import it anyway. |
| `errors` | `confirmUsernameMismatch`, rule `usernameMismatch` |
| Returned by | `POST /api/imports` (`startImport`) |

The export's `user.json` names another ListenBrainz user than the current account's (compared without case). Nothing
is imported and nothing is left behind. The same upload with the query `confirmUsernameMismatch=true` imports the
listens into the current account (ADR-0006, ADR-0016).
