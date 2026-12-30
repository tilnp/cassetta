# 0012. Hidden vs excluded

- **Status:** Accepted; amended 2026-12-07 (see [Amendment](#amendment-2026-12-07-display-names)) and 2026-12-10
  (see [Amendment](#amendment-2026-12-10-filed-under-a-hidden-artist-and-credits-for-guests)) and 2026-12-13 (see
  [Amendment](#amendment-2026-12-13-what-a-guest-sees-besides-entities) and
  [Amendment](#amendment-2026-12-13-where-a-guest-sees-statistics)) and 2026-12-14 (see
  [Amendment](#amendment-2026-12-14-the-overview-redesign)) and 2026-12-20 (see
  [Amendment](#amendment-2026-12-20-the-day-timeframes-and-single-days)) and 2026-12-25 (see
  [Amendment](#amendment-2026-12-25-cover-art-for-guests) and [Amendment](#amendment-2026-12-25-rewind)) and 2026-12-29 (see
  [Amendment](#amendment-2026-12-29-no-calendar-periods-for-guests) and
  [Amendment](#amendment-2026-12-29-about-and-the-username))
- **Date:** 2026-12-04

## Context

Some entities shouldn't appear in charts (an embarrassing guilty pleasure, a podcast) and some listens shouldn't
count at all (white-noise tracks, a sleep playlist, test scrobbles).

## Decision

- `visibility` on artists, releases and tracks: `0` shown, `1` hidden, `2` excluded.
  - **Hidden:** not in top lists; its listens still count in play totals, heatmap
    and time. For guests, **distinct counts** (artists, releases, tracks) leave hidden entities out, so a count
    never reveals that a hidden item exists; the admin's distinct counts include them.
  - **Excluded:** its listens don't count anywhere, including listens of it that arrive later.
- Listens carry `excluded INTEGER NOT NULL`: bit 1 = excluded by hand (a single listen), bit 2 = excluded through an
  excluded entity. Stats filter `excluded = 0`.
- Bit 2 is written by ingest only (new listens of excluded entities), through one function,
  `RecomputeExcluded(listenIDs)`. `cassetta check` and a property test assert after every ingest that
  bit 2 matches entity visibility.

## Consequences

- Stats never join entity tables just to filter excluded listens.
- Changing visibility rewrites listen rows, so whatever sets it must go through that function too. Nothing in the app sets it yet
  (ADR-0011, parked): everything is shown.

## Amendment (2026-12-07): display names

"Counts nowhere" is about statistics. **Excluded listens still count towards display names** (owner decision, open
question 19): an entity's display name is the spelling its listens submitted most often (M3: most plays, then the
spelling heard first, then byte order; never for a locked name), and every listen of it votes, excluded or not. A
name is the submitted spelling, not a statistic, and an excluded entity still needs a name in the admin's views.
Excluding or un-excluding listens therefore never renames anything.

## Amendment (2026-12-10): filed under a hidden artist, and credits for guests

Owner decisions on open questions 29 and 30 (M7, PR #8). Hiding is per entity, but an entity also appears inside
others: a track and a release are filed under an artist, and a track's credit and title name its artists. Showing
those would name a hidden artist where a guest sees it, against "a count never reveals that a hidden item exists".

- **Filed under a hidden artist:** a track whose primary artist is hidden, and a release whose album artist is
  hidden, are hidden too: left out of their chart and of a guest's distinct counts. Their listens still count for
  every other entity (the track's co-artists, the release's tracks) and in play totals, heatmap and time. A co-artist
  of a credit is not "filed under": a track whose hidden artist is only featured stays charted.
- **Credits for guests:** an artist credit the API shows a guest (a credit list or a credit string, of a track or a
  release, in any response) leaves hidden and excluded artists out, so a visible collaboration never reveals a
  hidden co-artist. The admin sees every credited artist.
- **Titles for guests:** a title's feat. part is a credit string too, so a guest sees track and release titles
  without their feat. parts (`keys.WithoutFeats`, the submitted spelling kept), always, not only when a featured
  artist is hidden: which titles were shortened would itself point at hidden artists. A track's credit list names
  the featured artists a guest may see. The admin sees the titles as stored.
- **A title that starts with a feat. part** (owner, 2026-12-10, open question 32), such as "feat. Hidden" or
  "Featuring Hidden": unbracketed at the start, it isn't a feat. part to the key (ADR-0010: an unbracketed part
  follows a word), so it isn't credited, yet it names the artist. For a guest's display only, a leading unbracketed
  "feat." or "featuring" part (any case) is dropped like any other ("feat. Hidden - Song" shows "Song"; nothing left
  is "Untitled track" or "Untitled release", below). "ft." is not ("Ft. Lauderdale" stays a title). Keys and
  ADR-0010 are unchanged.
- **A title that is nothing but feat. parts** (owner, 2026-12-10, open question 31), such as "(feat. Hidden)", would
  be empty without them: a guest sees it as "Untitled track", never as stored, which would name the featured artist
  (such a title's key falls back to the whole title, so that artist isn't even credited). A release title is
  filtered by the same function, so it shows a guest "Untitled release" (the same rule for the other title a guest
  sees; the owner confirmed this wording on 2026-12-10, PR #8). The admin sees the title as stored.
- **Which credit a track shows** (M7, top tracks): the credit with the most counted plays of the track in the
  timeframe; a tie goes to the credit heard first there (the owner's "first created", in a form a rebuild keeps:
  ids don't survive one, ADR-0028), then to the credit's identity (raw name, artist names, MusicBrainz artists, title
  feats) in byte order; the owner confirmed this tie rule on 2026-12-10 (PR #8). "Heard first" is local time, the
  earliest `local_ts` (owner, 2026-12-10, open question 33), like every period (ADR-0014): in a DST fall-back hour,
  whose local times repeat, a play can count as heard before an earlier one. That only decides between credits tied
  on plays, and stays deterministic and the same after a rebuild. Its artists are shown in credit order (ADR-0008).
  A release shows only its album artist, never hidden in a chart a guest sees; a release credit list added later
  follows the rule above.
- The result cache stays role-free (ADR-0013): the store returns every credited artist with its visibility, and the
  service filters a copy for a guest; the cached entry serves both roles unchanged.

Consequences: every response that shows a credit or a track title to guests (the overview's charts, Rewind) filters
it in its service, with a test that a guest's answer leaves a hidden co-artist out and the admin's keeps it. Any other
page with statistics would be admin-only (amendment of 2026-12-13 below).

## Amendment (2026-12-13): what a guest sees besides entities

Owner decisions on PR #11 (M8a review). Hiding keeps entities from guests; two more things a guest sees are now
the admin's choice or left out, so a guest learns no more of the owner's habits than the admin allows:

- **The heatmap** (plays per day) is shown to guests only when the admin turns on `guest_heatmap` (off by
  default); hidden entities' listens still count in it, excluded ones don't. Which timeframes a guest may use, and
  that a guest's custom range is whole calendar months, are in ADR-0014's amendment of the same day.
- **Streak dates** (the first and last day of a streak) name single days, so they follow the heatmap setting: a
  guest without `guest_heatmap` sees each streak's length but not its dates. Counts over days (streak lengths, days
  active) are always shown (ADR-0014's amendment).
- **Error details:** the frontend shows a 5xx's `requestId` only to the admin, who can look it up in the server log;
  a guest sees the generic message alone. The API still returns the `requestId` to every caller (ADR-0025).

## Amendment (2026-12-13): where a guest sees statistics

Owner decisions at the start of M8b.

- **Two places.** A guest sees statistics only on the overview (`/`, with its full charts behind "View all",
  which page through the same top lists) and on Rewind (M10), within the scope the admin allows: the guest access
  periods (ADR-0014), shared by both, and the revealing details, each its own toggle (the heatmap now; Rewind's in
  M10). A guest's only other page is Settings (appearance and "Sign in"). A guest's navigation is therefore Home,
  Rewind (when the admin allows it) and Settings.
- **Everything else is admin-only.** A search (ADR-0027, parked) and any later page with statistics, such as artist
  or album pages, are admin-only unless a later decision says otherwise: their operations keep the spec's default
  admin security (ADR-0015), so `TestEveryOperationIsGuarded` covers each one as it lands, and the navigation
  never shows them to a guest.
- **Accepted limit: differencing over time.** A guest who checks every day can work out the plays of each day from
  a period that grows or shifts daily: the current month or year, all time, the rolling presets (the difference of
  today's and yesterday's totals is yesterday's plays, and the like). The owner accepts this: no mitigation (such as
  delayed or rounded figures). (Corrected 2026-12-20: this said that single days are hidden from a single visit and
  that the settings need no hint; neither holds, see the
  [amendment](#amendment-2026-12-20-the-day-timeframes-and-single-days).)
- **Accepted limit: the first listen's day.** The all-time average daily plays divides the plays by the days from
  the first listen's local day to today (ADR-0014), and a guest sees both the plays and the average, so plays ÷
  average gives that day, even with `guest_heatmap` off. The owner accepts this (open question 37, 2026-12-14): the
  first listen's date isn't sensitive. No mitigation (the average isn't left out or rounded for guests).

## Amendment (2026-12-14): the overview redesign

Owner decisions in the review of PR #12; they change the amendments of 2026-12-13 where they say otherwise.

- **No full charts.** The "View all" pages are gone: a guest's statistics are the overview (its all-time stats, the
  heatmap, and the top lists with their "Show more" dialog) and Rewind (M10).
- **Top lists are capped for guests:** at most 10 entries per list (the overview shows 5 artists, 5 albums and 10
  tracks), or at most 25 when the admin turns on "Show more (top 25)" (`guest_show_more`, off by default). The
  services enforce it: a guest never gets an entry past the cap's position in the chart, whatever `limit` and
  `offset` ask, and a guest's `total` is at most the cap, so the response doesn't say how far a chart goes beyond
  it. The admin's
  charts are uncapped (the spec's `limit` maximum applies).
- **The heatmap is on for guests by default** (ADR-0014 amendment of the same day): a new installation shows guests
  plays per day and the streak dates until the admin turns it off. The rule that streak dates follow the heatmap is
  unchanged.
- **Periods:** the guest access periods are now two groups, the overview's and Rewind's (ADR-0014 amendment of the
  same day); everything else about where a guest sees statistics, and the accepted limits, stays.

## Amendment (2026-12-20): the "Day" timeframes and single days

Owner decisions on the iteration 1 review (area A6). They correct the differencing limit of 2026-12-13. (Corrected the
same day: the first version took the owner's "day view" for a per-day page and named only Rewind's `day` kind.)

- **The "day view" is the overview's "Day" timeframe**, the last 24 hours (`last-24-hours`), one of the guest
  timeframes the admin turns on or off (`guest_timeframes`). **Rewind's "Day" period** (`day`, M10) follows the same
  rule. Each has its own checkbox; neither is a setting key of its own.
- **Separate from the heatmap.** The heatmap (`guest_heatmap`) and the "Day" timeframes are separate guest settings;
  none implies another.
- **Defaults** for a new installation: the heatmap on, both "Day" timeframes off (as seeded since 2026-12-14).
- **What turning off "Day" does:** the overview (or Rewind) doesn't offer it to a guest, and the API refuses a guest
  that kind. For both, it does **not** guarantee that a single day's activity, its totals or its top-list items, can't
  be derived by differencing overlapping periods, within one visit or across visits. Within one visit, on 31 December
  the month minus the last 30 days is 1 December. With the heatmap on, a guest sees each day's plays anyway.
- **Accepted limit:** the owner accepts this; the allowed periods stay as they are, with no mitigation. The guest
  access settings get a short hint that says so.

## Amendment (2026-12-25): cover art for guests

Owner decisions at the start of M12 (ADR-0022).

- **A guest gets a cover only for what they may see.** The cover of a hidden or excluded album, track or artist, or of an album or a
  track filed under a hidden artist, is a 404 for a guest, the same as for an address that was never valid. The admin gets it.
- **A hidden album never stands in.** The cover of a track or an artist never comes from a hidden or excluded album, or from one
  filed under a hidden artist, for the admin either: one choice serves both roles (ADR-0013's cache stays role-free).
- **The release's MBID is never sent**, to anyone: it could be looked up and name a hidden featured artist.
- **Accepted limit: what is printed on a cover.** A visible album's cover can show the name or face of a hidden featured artist.
  Cassetta can't tell. The admin can hide the album or switch covers off.
- **Accepted limit: a day in the browser.** A cover a guest already loaded can stay in that browser for up to a day after it was
  hidden.

## Amendment (2026-12-25): Rewind

Owner decisions for M10; the whole list is in [ADR-0034](0034-rewind-for-guests.md).

- **Hidden entities are in no ranked card or list of Rewind**, for the admin either, as in the top lists. Their listens count in the plays, listening
  time, days, clock, weekdays and sessions. Excluded ones count nowhere.
- **Exact listens.** The first and the last track of a period (bookends) are for the admin only. A guest sees that the 50,000th listen was reached, never which
  track it was. The admin sees the true listen, also when its track is hidden, since leaving it out would show a wrong one.
- **The cap on a guest's top lists** applies to the wall of covers too: 9, or 18 with `guest_show_more`.
- **Accepted limits:** those of ADR-0034, and that Rewind's limits on how far back a guest may go don't apply to the statistics API, which answers the
  calendar kinds in `guest_timeframes`.

## Amendment (2026-12-29): no calendar periods for guests

The statistics API no longer answers guests calendar periods (ADR-0014). So Rewind's `day` kind of the amendment of 2026-12-20 is never open to them, and the limit above, that Rewind's limits
don't apply to the statistics API, remains only for a custom range, where the admin allows one. The rest of that amendment stays: turning off the overview's "Day" doesn't keep a single day
secret.

## Amendment (2026-12-29): About, and the username

Owner decisions for the About page (#179).

- **A guest's pages** are now Home, Rewind (when the admin allows it), Settings and About. About has no statistics: the app's name, version, source, license, and what the version changed.
- **The ListenBrainz username is the admin's alone.** It is in Settings › Account. No page a guest sees has it, nor does any answer to a guest: not in a body, not in a header, not in an error.
  `TestNoAnswerToAGuestHasTheUsername` asks the real server for every operation of the spec, the pages and their files, and a browser test looks at everything a guest's browser receives.
- **What the version changed** is the same text for both, so "Before you upgrade", which is for whoever runs the server, is left out of it (ADR-0032).
