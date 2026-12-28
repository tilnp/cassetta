# 0011. Staged edits, Apply is final

- **Status:** Accepted; amended 2026-12-28 (see [Amendment](#amendment-2026-12-28-the-owners-decisions-for-m11a))
- **Date:** 2026-12-04

## Context

The admin fixes the catalog: rename, merge, hide, exclude, set an album artist, move a track to another
release. Edits rewrite resolved columns on many listens and move keys; a wrong merge should be caught before it happens, not undone after.

## Decision

- Edits are staged in a **tray** (one draft changeset at a time, enforced by a partial unique index on
  `changesets(status) WHERE status = 'draft'`).
- **Preview:** the draft is applied inside a SAVEPOINT, the affected stats are read, then rolled back.
- **Apply** takes the global job lock (ADR-0017) and holds the single writer throughout. First it takes a `VACUUM INTO`
  snapshot (keep the last 5 under `/data`), outside any transaction because SQLite refuses `VACUUM` inside one; then, in
  one transaction, it applies the changes in order, runs the invariant checks and commits. Apply is final: there is no
  per-change undo. The way back is restoring a snapshot.
- **Every merge op is specified against every UNIQUE or PRIMARY KEY it touches**, with a test where both sides
  already hold a row:
  - `artist_keys`, `release_keys`, `track_keys`: keys move to the target; releases and tracks of merged artists
    cascade-merge when their keys collide;
  - `credit_artists`: in a credit naming both source S and target T, S's row is deleted (T keeps the lower
    position), the rest are repointed, then `primary_artist_id` and display names of the touched credits are
    recomputed;
  - `entity_mbids`: insert-or-ignore into the target, then delete the source's rows;
  - `track_release_rules` (primary key `(track_id, from_release_id)`): when repointing a source's rules collides
    with a rule the target already has, the target's rule wins and the source's is dropped; a rule that becomes
    A → A (its from and to releases merged) is deleted;
  - `home_pins` (the target keeps its slot), `suggestion_dismissals` (pairs that
    collapse to a = b or to a duplicate are deleted).
- **Move track to release** is an explicit op: the track's listens on release A move to release B, and a
  `track_release_rules` row (stored with natural refs, ADR-0028) makes later listens of that track on A resolve to B at
  ingest. It is the only op that creates these rules. When a rule is created, chains are collapsed (rules are per
  track): the track's rules that pointed at A now point at B, and if B already has a rule B → C the new rule points at
  C, so a lookup is one step. A move that would create a cycle (B → … → A) is rejected when it is staged.
- A property test runs random merge sequences over credits that share artists and expects Apply never to fail on
  a constraint.
- Change payloads store natural references, not just ids (ADR-0028).

## Consequences

- Snapshots cost disk (up to 5× the DB size).
- The changes engine is iteration 2 (M11). Its tables (`changesets`, `changes`, `track_release_rules`) arrive in the
  M11 migration, not in `0001`; until then nothing enforces the one-draft rule because there are no drafts.

## Amendment (2026-12-28): the owner's decisions for M11a

They replace the decision above where they say otherwise. [docs/TODO.md](../TODO.md) has the slices. The details of a part (how a trial run works, what the API answers) are added here with the part that builds it.

**Operations:** rename and original name, merge, hide and show again, exclude and count again, set the album artist, move a track to another album. Not part of M11a, and nothing in it may rule them out: two songs that are one track
([#167](https://github.com/tilnp/cassetta/issues/167)), overrides for how an artist string is split ([#168](https://github.com/tilnp/cassetta/issues/168)), edits of a single listen ([#169](https://github.com/tilnp/cassetta/issues/169)), undoing one applied group of edits ([#170](https://github.com/tilnp/cassetta/issues/170)) and the admin's own cover ([#166](https://github.com/tilnp/cassetta/issues/166)).

**Merges are final.** There is no unmerge. Hide, exclude and rename have an opposite edit; an album artist and a moved track are set again. The way back from anything else is a backup.

- Of different visibilities the stricter one wins: excluded before hidden before shown.
- The target's name is kept, and stored in the applied change, so that a rebuild or a restore gives the same one. So it is for the albums and tracks that an artist merge joins.

**The queue** is on the server, so it survives a reload. Nothing changes in the catalog or for guests before Apply.

- Every edit has its own Apply and Cancel; the whole queue has Apply all and Cancel all. Cancel all asks for confirmation, one edit doesn't.
- No other edit is ever applied or canceled silently. If one needs another, the API says which, and the page offers both or neither.
- Apply all is one transaction: everything or nothing. After an Apply, an import or a sync the queue is checked again; an edit that no longer fits is marked, not dropped.

**The warning before every Apply** says that merges are final, without a "don't warn me again". Its numbers come from a trial run: how many artists, albums and tracks are joined, the resulting names, and each shown item that would be hidden or
excluded, with its plays. The trial runs when the warning is opened, one at a time, for at most 15 s, and is always rolled back. While a job runs, it says which one instead of waiting. Past the limit the warning says that the numbers are missing.

**A backup instead of a `VACUUM INTO` snapshot** (ADR-0019), kept on the server, managed on the page:

- One per 30 minutes, counted from that backup. The first Apply makes it, and the first one after the 30 minutes makes the next. The time is fixed, not a setting.
- A new one is made earlier if the last is no longer a good way back: deleted or damaged, or an import, a restore, a rebuild, or a full or range sync that changed listens has run since. A normal sync doesn't count, because a sync brings those
  listens back.
- The warning says which it will be: "A backup is made first", or "The way back is the backup from 18:40. Restoring it also undoes the 7 edits applied since.", with "Make a new backup first", off by default.
- If a backup is due or was chosen and can't be made, nothing is applied.

**The steps of an Apply:**

| Step | Writer held | If it stops here |
|---|---|---|
| Take the job lock; 409 `job-running` if it is taken | no | nothing changed |
| Make the backup and check it, if one is due or chosen | no | nothing applied; the unfinished file is deleted at the next start |
| One transaction: the changes, the invariant checks, `db_generation`, the changeset | yes | nothing applied |
| Names, covers, `PRAGMA optimize`, the outcome | for a short time | applied; the next start does the rest |
| Release the lock, delete old automatic backups, warm the cache | no | the next run does it |

So Apply no longer holds the writer while the way back is made. Pages show the old data until the commit, and a sign-in waits only during the transaction.

**Measured before building** (2026-12-28), with throwaway code on the development machine: 1M `internal/synth` listens, 30 % of them spelled a second way, covers on 60 %. The largest artist has 326,774 listens as primary artist under two names; joining these joins 928 albums and
5,432 tracks too, the dearest edit there is.

| Edit | Trial run, with its rollback | Apply's transaction, with the invariant checks |
|---|---|---|
| merge two small artists | 1 ms | 2.3 s |
| exclude the largest artist (163,679 listens) | 1.8 s | 6.1 s |
| count it again | 1.7 s | 6.0 s |
| merge the largest artist's two names | 2.2 s | 5.8 s |
| 50 mixed edits | 25 ms | 2.9 s |
| merge the largest artist into the next largest | 77 ms | 3.0 s |
| **Limit** | **15 s** | **20 s** (sign-ins give up at 30 s, ADR-0015) |

- The invariant checks take 2.3 to 3.8 s of every Apply, whatever its size. The numbers of a trial run aren't in these times.
- The rollback takes at most 29 ms. The WAL file grows to 388 MB, and is cut back afterwards (ADR-0003).
- With `foreign_keys` on, no reference was broken. Switching them off gains at most 0.3 s and leaves rows behind that a cascade would have deleted, so they stay on.
- The backup and the rebuild are in [ADR-0013](0013-stats-without-counters.md#before-m11a-2026-12-28). `make bench` measures all of it again once it is built.
