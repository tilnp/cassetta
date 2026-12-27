# 0033. Rewind: its periods and how it is computed

- **Status:** Accepted; amended 2026-12-27
  (see [Amendment](#amendment-2026-12-27-the-admin-chooses-the-cards))
- **Date:** 2026-12-25

## Context

Rewind (M10) shows one week, month, year or all time as a page of cards: totals, top lists, discoveries, comebacks, milestones and more. Several
cards need everything heard before the period (what is new, how long an artist was away, which listen was the 50,000th), so a single query over the
period can't answer them. The first idea was a table of stored snapshots. It would have to be invalidated for every sync, edit, timezone change
and restore, beside the result cache that already does this (ADR-0013).

## Decision

**Periods.** Rewind knows four kinds, each with one address: a year (`2025`), a month (`2025-03`), an ISO week (`2025-W14`) and `all`. There is no day:
`2025-03-14` is a 400. A period runs over local days (ADR-0014). Which periods a guest may open is in ADR-0034.

**Only periods that are over** (owner, 2026-12-26), with one exception for the year; every date is a local one in the configured zone:

- a **week** is available from the Monday after it, a **month** from the 1st of the next one. A running one is treated like one in the future: a guest gets the 403, the admin
  an answer without listens;
- a **year** is available from 25 December on, as a **preview** until it is over. The API marks it (`preview`, and `until`, the day it runs to, today). It is computed again each
  day, also without new listens, since its last day is part of the cache's key. From 1 January the year is final;
- **all time** is always available and ends with today. In it and in a preview a listen dated in the future doesn't count.

Rewind opens on the newest available period of the first kind the viewer may open, in the order year, month, week, all time.

**No snapshot table and no migration.** A Rewind is computed from the listens when it is asked for and kept in the result cache of ADR-0013, in two parts:

- the **history**: one pass over all counted listens in the order they were heard, once per `db_generation`. It keeps when each entity was first
  heard, the long gaps between an artist's listens, and when each milestone was reached;
- the **period**: one pass over its listens, plus the top lists and totals the overview already has.

A write that changes statistics raises `db_generation`, and both are computed again when next needed. So a past period is also computed again after a sync that
brought listens, and after a restart (accepted by the owner). Both parts are the same for the admin and for guests: what a guest may not see is left
out of a copy, in the service. The limits of ADR-0013 on a request's statistics apply.

**Warm.** After an import, a sync that brought listens, a restore, a timezone change and at a start, the history, the newest available year, month and week, and all time
are computed in the background. A shutdown ends that at once.

**Budgets** at 1M listens (p95): a warm answer ≤ 50 ms; a week, a month or a year ≤ 1 s once the history is warm; all time ≤ 2.5 s; the history alone
≤ 2.5 s. `make bench` checks them; the measurements are in ADR-0013.

**Memory.** One computation may take about 64 MiB of live memory (owner, 2026-12-26; ADR-0018 bounds an import the same way): the list of who is credited where, the
history, and the passes over the period and the one it is compared with, all together. At a million made-up listens it is 11 MiB. One that needs more, which only an import made for
it reaches, isn't done: Rewind is a 503 then, and the log says why. The import, the sync and the overview go on. **One computation runs at a time;** the others wait without holding a
connection, within the time a request has (ADR-0013), and leave when their client does. What is already computed is answered without waiting,
and so is a period without listens on its days and on those it is compared with, which the history knows.

**The order of listens** is their local time; at the same local second `listened_at`, then ListenBrainz's id (`recording_msid`). Nothing depends on row ids, so
a rebuild gives the same 50,000th listen (ADR-0028).

Among equals the one heard first in the period comes first, except in the top lists, which are the overview's (by name).

**Comparisons** (± %, climbers and fallers) are with the whole previous period; a year's preview is compared with the same dates of the year before ("the same days"). Today counts on
both sides, so the change reads slightly low until the evening. There is no ± % for all time, when the history starts after the previous period's first day, or when that span had 0 plays; a number
that was 0 there has none either.

**The cards.** A card without enough data is left out of the answer; there is no empty card.

| Card | Periods | When it shows, and its rule |
|---|---|---|
| Main | all | plays, listening time, days active, distinct artists, albums and tracks |
| Top artists, albums, tracks | all | 5 each; the first artist with its share of the plays and its first listen ever |
| Cover wall | all | at least 9 albums with a cover among the 500 most played, at most 18 |
| New discoveries | week, month, year | entities first heard in the period; not in a period that contains the first listen; the biggest find needs 5 plays |
| Comebacks | month, year, all | back after at least 6 months, with 10 plays before and 5 after, all 5 in the period; at most 3, longest gap first; all time shows the longest one |
| Breakdown | all | a week's and a month's days, a year's months with the track of each, all time's years |
| Diversity | all | the plays with at least one of the ten top artists, so never over 100 %; artists played once |
| Clock, weekdays | all; not a week | plays per hour and per weekday |
| Top days, longest streak | not a week | the 3 days with the most plays |
| On repeat | not a week | at least 10 plays of one track in one ISO week |
| Deep dives | not a week | albums with at least 5 different tracks played; "N tracks played", never "completed" |
| Loyal favourites | year, all | in the top 10 of every full month of the year (at least 3; a preview's December isn't one), or of every year (at least 2); a month or year without listens doesn't count; at most ten are listed, and `count` says how many there are |
| Climbers and fallers | week, month, year | changes of rank into and out of the top 10; needs a listen on the days compared with, but not that the history covers them |
| Best duo | all | two artists credited together at least 10 times; a credit of more than 32 artists, a compilation's list, hidden ones counted, makes no pairs |
| Your milestones | all | plays: 1,000, 5,000, 10,000, 25,000, 50,000, then every 50,000; minutes: 10,000, 25,000, 50,000, 100,000, then every 100,000 |
| Artist, album, track milestones | all | at most 3 each; artists 100, 250, 500, 1,000, then every 1,000; albums 50, 100, 250, 500, then every 500; tracks 25, 50, 100, then every 100 |
| Longest session | all | listens that began less than 30 minutes apart; it lasts to the end of the last one, which counts for at most 30 minutes |
| Biggest binge | all | at least 10 plays in a row with the same artist |
| Bookends | year, all | the first and the last track of the period; a preview and all time the first only |

**The API.** `GET /api/rewind/{period}` answers every card the caller gets, `GET /api/rewind` the periods the caller may open and which of them have
listens. It also names each of their kinds' running period as upcoming, with the day it opens (owner, 2026-12-26), and nothing else of it: no number, not even whether anything was
heard. Its own address is still treated like one in the future.

## Consequences

- No second store to keep in step with merges, hiding and rebuilds: the edits of M11 raise `db_generation`, and Rewind needs nothing more.
- The first request after a sync pays for the computation unless it is warm. The benchmark guards how long that takes (ADR-0013).
- Accepted limit: sessions use local time, so the night of a clock change can split a session or join two.
- Tests: the history equals a plain recount of random listens; a table of when each kind is available and of comparison spans; a preview that changes from one day to the next without new listens; for each card its numbers, when it is absent, and what a guest gets.

## Amendment (2026-12-27): the admin chooses the cards

Owner decisions of 2026-12-27.

- **One setting, `rewind_cards`,** for everyone: the list of the cards that are switched off. It holds for all periods. What guests may see is decided on top of it, by the guest
  access as before (ADR-0034).
- **Every card can be switched off but the main one,** the bookends and the cover wall included. The breakdown by days, months or years is one card. The header is no card.
- **It removes a card, not the information.** Other cards, the overview and the statistics API may still say the same. Climbers, for example, name most of the top artists.
- **The server leaves the card out,** for the admin too. The answer doesn't say why a card is absent: switched off looks like not enough data, and the page gives no hint
  either. The other cards keep their order, and the rows fill as with any set of cards.
- **Nothing is computed again.** The cards are left out of the copy that is made for each caller, after the cache. The setting isn't statistics, so `db_generation` stays.
- **One definition** (`domain/rewind`) says which cards there are and on which periods each appears. Rewind follows it, and the settings show it.
- **Reading ignores a card it doesn't know,** so a list that a later version stored never breaks the page. A value that isn't a list of names is an error (a 500), for the admin
  too. Saving refuses an unknown card, and a request without the list: only an explicit empty one switches every card on.
- **Accepted limit:** a version that doesn't know a card drops it from the list when the cards are saved there. After the next upgrade that card is on again.
