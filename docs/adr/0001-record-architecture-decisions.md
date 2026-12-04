# 0001. Record architecture decisions

- **Status:** Accepted
- **Date:** 2026-12-04

## Context

Cassetta is built in small slices over many sessions, often by an AI assistant working from the repository alone.
A decision that lives only in a conversation is lost, and a decision without its reasons gets re-litigated or
silently reversed.

## Decision

- Every decision that is expensive to change, or that a future change could reverse by accident, is an ADR in
  `docs/adr/NNNN-title.md`, using [the template](0000-template.md): status, date, context, decision, consequences.
- ADRs are numbered in order and never renumbered. A changed decision gets a new ADR that supersedes the old one, or
  an amendment section in the old one with its own date when the change is small.
- `CLAUDE.md` keeps a one-line digest of each ADR, updated in the same change as the ADR.
- A decision that belongs in an ADR is never guessed: if it is open, work stops and the owner is asked.

## Consequences

- Reviewers can check a change against written decisions.
- Writing an ADR costs a little time on every significant change; that is the point.
