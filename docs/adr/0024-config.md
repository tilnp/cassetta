# 0024. Configuration

- **Status:** Accepted; amended 2026-12-29 (see [Amendment](#amendment-2026-12-29-the-password-is-no-configuration))
- **Date:** 2026-12-04

## Context

Deployment-time configuration (secrets, paths, addresses) and runtime state set in the UI (LB username, timezone,
guest visibility, sync schedule, theme) change at different times and by different people.

## Decision

- **Deployment config:** environment variables with the `CASSETTA_` prefix only, each also accepted as `*_FILE`
  (a path to read the value from, for Docker secrets). Parsed once at startup into a typed, validated `Config`;
  on any error the process exits with a clear message naming the variable (never its value).
- `.env.example` lists every variable with a placeholder and a comment; `docs/deploy.md` has the table (until 2026-12-24 the
  README had it).
- **Runtime settings** live in the database (`settings`), editable by the admin in the UI. The LB username is the
  exception: it lives only in `accounts` (ADR-0016), never in `settings` or env. Env values may seed a
  setting's initial value (e.g. `CASSETTA_TIMEZONE`) but never override what the admin chose.
- No config files, no flags for configuration (flags are for subcommands only).

## Consequences

- One place to look for every deployment knob; a typo fails at boot, not at first use.

## Amendment (2026-12-29): the password is no configuration

`CASSETTA_ADMIN_PASSWORD_HASH` and `CASSETTA_ADMIN_PASSWORD_HASH_FILE` are no settings any more: the password is in the database (ADR-0015). `serve` warns when one of them is still set. Its value is read only
to take over the password of an installation from 0.6 or older, outside the `Config`, so an invalid one stops no start that doesn't need it. No variable is required now.
