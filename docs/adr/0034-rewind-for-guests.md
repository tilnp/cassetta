# 0034. What guests see in Rewind

- **Status:** Accepted; amended 2026-12-27 and 2026-12-29
  (see the amendments on [the cards](#amendment-2026-12-27-the-admin-chooses-the-cards) and on [the running week or month](#amendment-2026-12-27-the-week-or-month-that-is-still-running),
  and on [the statistics API](#amendment-2026-12-29-the-statistics-api-has-no-calendar-periods-for-guests))
- **Date:** 2026-12-25

## Context

Rewind says more about the owner than the overview: single days, hours, sessions, the exact 50,000th listen. The overview's guest access is a list of
timeframe kinds (`guest_timeframes`, ADR-0014) without a limit on how far back they go. That is too coarse for pages that name weeks and months
one by one.

## Decision

**One setting of its own, `guest_rewind`**, set with the other guest access settings in one write (ADR-0015):

| | Default | How far back |
|---|---|---|
| Year | on | the newest available one and 5 before it |
| Month | on | the newest available one and 12 before it |
| Week | off | the newest available one and 4 before it |
| All time | off | no limit |
| Single days | off | |
| Listening habits | off | |

- How far back is a number from 0 to 999, or every period, counted from the newest available period (ADR-0033); 0 is only that one. So on 25 December, when a year's preview
  opens, the oldest open year closes.
- **An existing installation** gets it once, from `guest_timeframes`: a kind that is off there starts off, one that is on gets the default above, all
  time starts off. `guest_timeframes` is only read. From then on the two are independent.
- The settings page warns when a finer kind reaches further back than a coarser one, and saves it anyway.
- Unset or malformed, it fails closed (a 500), like the other guest settings.

**The statistics API stays as it is.** `/api/stats/*` still answers a guest the calendar kinds in `guest_timeframes`. Accepted limit: Rewind's limits
don't apply there. Whoever wants them to hold turns the calendar periods off for the overview; the settings page says so.

**One refusal.** A kind that is off, a period too far back and one that isn't available yet, still running or in the future, are the same 403, whether or not the period has listens.

**Upcoming periods.** A guest is told of the running week, month or year of a kind that is open to them, with the day it opens (ADR-0033), which only depends on the date. Of a kind
that is off they are told nothing.

**The heatmap's days** lead to Rewind: to their week, or to their month where weeks are off or don't go back that far, or nowhere if neither is open. A day in a running week or month leads to its page
too, which says when it opens (owner, 2026-12-26). Nothing new is told by that: the upcoming period is named anyway.

**Dates.** Every date a guest gets goes through one function, which gives the finest one the guest may open: the day with "Single days", else the week
if its Rewind is open to guests, else the month, else none. A week or a month that isn't available yet isn't open, so a day in it gets a coarser date or none, except as the amendment
on [the running week or month](#amendment-2026-12-27-the-week-or-month-that-is-still-running) says. A guest never gets a time of day.

**Per card:**

| Card | A guest gets it |
|---|---|
| Breakdown by days | with "Single days" |
| Breakdown by months, by years | when guests may open months, years; how far back doesn't matter. The month or year that isn't over is there too, marked "so far" (owner, 2026-12-26) |
| Clock, weekdays | with "Listening habits" |
| Top days and longest streak | with "Single days" |
| Bookends | never, whatever is allowed or hidden: the first and last listen are exact listens |
| Longest session, biggest binge | yes, their day only with "Single days", else no date at all: they are what one day held |
| Your milestones | without the track of the listen |
| Cover wall | 9 covers, 18 with "Show more"; the other cards are never longer than their lists, so the cap on top lists (ADR-0012) doesn't touch them |
| every other card | yes, its dates by the rule above |

**Hidden entities** (ADR-0012) are in no ranked card or list, for the admin either. Their listens count in the plays, listening time, days, clock,
weekdays and sessions. A guest's distinct counts leave them out, and a guest's credits and titles are filtered as on the overview. The admin's bookends and play
milestones show the true listen, also a hidden one.

**What the viewer may open** is in `GET /api/viewer`, so the web app shows only that. The services enforce it.

**Covers.** A guest gets covers while any timeframe or any kind of Rewind is open to guests (ADR-0022).

## Accepted limits

Not mitigated:

- Someone who looks every day can work out each day's plays, from all time and from a year's preview.
- Comparisons say something about the period just before the oldest one a guest may open.
- Cards use listens from outside the periods a guest may open: when an artist was first heard, how long a comeback's gap was, which number a milestone has.
- A finer kind that reaches further back than a coarser one can rebuild most of a period that isn't open.
- When the weeks a guest may open begin inside a month, a date shown as that month lies in its days before them.
- **"Single days" hides the views by day, not every way to work out a day** (owner, 2026-12-26). What guests may open can, taken together, narrow a date down to one
  day. The settings page says so; whoever needs single days to stay private closes Rewind for guests.
- With the heatmap on and "Single days" off, the biggest day is still the darkest cell of the heatmap.

## Consequences

- All rules are in `services/period`; the cards ask it and decide nothing themselves.
- Tests: a table of periods against settings; no date finer than what is open, for random settings; random catalogs with hidden entities, whose
  names, ids and exact dates never appear in a guest's answer.
- The setting joins the backup, whose format version becomes 2 (ADR-0019).

## Amendment (2026-12-27): the admin chooses the cards

- **A card that is switched off** (`rewind_cards`, ADR-0033) is off for guests too. One that is on is shown to guests by the rules above, which don't change. An upgrade therefore opens
  nothing: every card starts on, and `guest_rewind` stays as it is.
- **One function** (`domain/rewind`) says what keeps a card from guests, or a part of it. The cards ask it, and the settings page shows its answer.
- **The page never says that guests see less than they do.** One line stands for every period of a kind, and the date of "On repeat" is a week that is open to guests in one
  period and not in the next. So where "Single days" is off and weeks are open, however far back, it says "the week only if it is open to guests or still running": a week that is
  too far back shows as its month, or without a date. Where weeks are off it says "without exact dates", as for the cards whose date is a day.
- **One state of the settings decides:** the guest access, the cards that are off and the timezone are read at once (`SettingsStore.Settings`), never one after the other.
- **A card that a later version adds** is on by default. If it shows guests a new kind of data, it comes with a guest setting that starts off. The change that adds the card decides which.

## Amendment (2026-12-27): the week or month that is still running

Before, a date in the running week or month was coarser or left out until that was over, though a year's preview shows the month as a bar anyway. Now, without "Single days", a
guest's date is:

1. the week, if they may open it, or if it is the running week and weeks are open to guests;
2. else the month, if they may open it, or if it is the running month, months are open to guests and weeks are off;
3. else no date.

- **"Open" and "off" mean the switch,** not how far back a kind goes.
- **The Rewind of a running week or month stays closed** until it is over, and what is said of a single day (the longest session, the biggest binge) still has no date without
  "Single days".
- **Only one running period is named,** the week or the month, never both: where weeks are open, a month named beside them would mean the few days that no week's name covers.
- **Accepted** (owner, 2026-12-27): on the first day of a running week (weeks open) or month (weeks off), its name means that exact day, and in the days after it only a few. It shows
  in all time and in a year's preview. Where weeks are open to guests, naming the running week can also narrow a date down to one day on other pages: the date in that week, another date
  in the same month, a missing date, or, for a comeback, the day the artist was last heard, as its two dates come with the months between them. With weeks 4 back and months 12 back, as
  the settings begin, the only new exact day that one date tells by itself is the first day of a running week; a test compares every page day by day.
  Weeks and all time are off for guests by default, and whoever needs single days to stay private closes Rewind for guests.

## Amendment (2026-12-29): the statistics API has no calendar periods for guests

It replaces "The statistics API stays as it is" (owner, [#146](https://github.com/tilnp/cassetta/issues/146); ADR-0014 has the whole decision).

- **`/api/stats/*` answers a guest no calendar period any more.** So a month or year too far back for a guest in Rewind isn't open in the API either.
- **Accepted limit: the custom range.** Where the admin allows it (off by default), a guest may ask for any whole calendar months, however far back. Rewind's limits don't apply to it.
- **Nothing changes for guests in Rewind:**

| | `guest_rewind` |
|---|---|
| A new installation | the table above, now a default of its own (`rewind.DefaultAccess`): it came from the default timeframe kinds, which no longer have a year and a month |
| An upgrade from 0.3 or older, a restore of its backup (format 1) | filled once from the calendar kinds stored in `guest_timeframes`, as before |
| An upgrade from 0.4 or 0.5, a restore of their backups (formats 2 and 3) | stays as stored |

- Tests have what guests may open in each of these cases as written-out values, so no change of a default moves them unseen.
