# Using Cassetta

What Cassetta does with your listens, and how to do the same things through its API. Installing it is in
[deploy.md](deploy.md).

- [First run](#first-run)
- [Importing a ListenBrainz export](#importing-a-listenbrainz-export)
- [Syncing with ListenBrainz](#syncing-with-listenbrainz)
- [Backing up and restoring](#backing-up-and-restoring)
- [What the statistics count](#what-the-statistics-count)
- [Cover art](#cover-art)
- [What guests see](#what-guests-see)
- [Keyboard shortcuts](#keyboard-shortcuts)
- [Changes you haven't saved](#changes-you-havent-saved)
- [Which version you have](#which-version-you-have)
- [The API](#the-api)

## First run

1. Enter the setup code from Cassetta's log ([where it is](deploy.md#docker)) and choose the admin password. If you close the browser after this, sign in with the password next
   time, and go on with the next step.
2. Enter your ListenBrainz username. Only the admin can do this, so nobody else can claim a new installation. The username
   can't be changed later.
3. Set your timezone in Settings › Timezone. It decides which day a listen belongs to.
4. Import your export (below), then let the schedule keep up with new listens.

If you have a backup of Cassetta, choose "Restore a backup" in step 2 instead. It brings the username, the timezone and the listens with it.

## Importing a ListenBrainz export

Download your export from ListenBrainz (your settings there, Export). Then upload the zip as it is in **Settings › Data**. The
page shows the upload's progress, the import's, and a report: new listens, listens that were already stored, and rejected
ones by reason.

- **Importing twice is safe.** Listens that are already stored are recognised, so only new ones are added.
- **An export of another ListenBrainz user** is refused until you confirm it ("Import it anyway").
- **One upload runs at a time.** A sync may run during the upload. If another job still runs when the upload is complete, the
  server waits up to 20 seconds for it. After that it refuses the upload, and you can send it again.
- **Limits:** the zip may have 1 GiB, and each listen 10,240 bytes, ListenBrainz's own limit. The other limits are in
  [ADR-0018](adr/0018-file-import-safety.md). Behind a reverse proxy, the proxy must allow bodies of that size:
  see [deploy.md](deploy.md).

## Syncing with ListenBrainz

Once set up, Cassetta fetches new listens on a schedule: every 6 hours by default, counted from midnight in your timezone.
**Settings › Schedule** changes the interval (1, 2, 3, 4, 6, 8, 12 or 24 hours) or turns it off. **Settings › Sync** starts one by
hand and lists the latest runs with their results.

Each scheduled sync goes back to 7 days before the newest stored listen. So it also picks up listens that were submitted
late, and listens that ListenBrainz has matched to another recording since.

**Import your export first.** A sync with nothing stored fetches your whole history, 1,000 listens a second.

There are three kinds:

| Kind | What it does |
|---|---|
| Incremental | Adds new listens and updates changed ones. The schedule uses this one. |
| Full | Replaces every stored listen with what ListenBrainz has now, so listens deleted there are deleted here. |
| Range | The same as full, for one period. Only through the [API](#the-api). |

A full or a range sync fetches everything first and then swaps it in at once. Two checks protect your data; if one fails, nothing changes:

- `countMismatch`: not every fetched listen could be stored.
- `vanishedGuard`: more than 10 listens and more than 1 % of the period would disappear, as in an outage that answers with
  empty pages.

After a full sync, the report compares the number of listens with ListenBrainz's own count. Fewer here is a `mismatch`. More
is normal (`lbBehind`), because that count can lag by days.

ListenBrainz asks its clients not to page through whole histories, so a full sync is never scheduled. Run it rarely. Syncs
started by hand are limited to 5, then one every 10 minutes.

**Sometimes ListenBrainz sends a web page instead of listens,** most likely its "Verifying your browser" check. Cassetta then asks again, up to 10 times with growing waits, so a sync can
take a few minutes longer. It never tries to get around the check. If a sync still fails with "ListenBrainz sent something other than listens", try again later, or wait for the next scheduled
one. The log line `sync failed` says in `reason` what came instead, for example `html instead of json` or `status 403`.

A failed sync never makes the server unready. Syncs only ever connect to `api.listenbrainz.org`, over HTTPS
([ADR-0017](adr/0017-sync.md), [ADR-0020](adr/0020-security-baseline.md)).

## Backing up and restoring

**Settings › Data › Download a backup** gives you a zip with everything Cassetta can't work out again: your listens, your settings and the sync history. You can
keep using Cassetta meanwhile. Keep the file private: it holds your whole listening history.

**Restore a backup,** on the same page, puts one back. It replaces everything, so you type "replace" first. A backup of another ListenBrainz user needs one more
confirmation, because it replaces the account too. Until the restore is done, everyone sees the old data; if it fails, nothing has changed.

- **What isn't in the backup is gone,** for example listens that came later. The next sync brings the last days back, and an import or a full sync the rest.
- **One upload runs at a time,** an import's or a restore's. During a restore, scheduled syncs are skipped.
- **Limits:** the zip may have 1 GiB, and 8 GiB unpacked. Cassetta never makes a backup over these limits.

Scheduled backups, the disk space a restore needs, and how to undo one are in [deploy.md](deploy.md#backups).

## What the statistics count

- **Days are your days.** A listen at 00:30 counts on the day it was in your timezone. A day on which the clocks change is one day.
- **The overview's periods** are rolling: Day is the last 24 hours, Week, Month and Year the last 7, 30 and 365 days.
  Custom takes any two dates, both included.
- **A play counts for every credited artist.** A song by two artists is a play for both
  ([ADR-0008](adr/0008-artist-credits.md)).
- **A track is a song, not a release of it.** Its single and its album version are one track
  ([ADR-0009](adr/0009-track-and-release-identity.md)).
- **Average daily plays** divides by the length of a rolling period, by the days so far of a calendar period or custom range
  that includes today, and for all time by the days since your first listen.
- **Results are cached** until the next import, sync or other change.

**Hidden and excluded** ([ADR-0012](adr/0012-hidden-vs-excluded.md)): a hidden artist, album or track is left out of the top
lists, but its plays still count in the totals. An excluded listen counts nowhere. Cassetta has no page to
hide or exclude anything yet, so nothing is hidden or excluded.

## Rewind

**Rewind** in the navigation shows a week, a month, a year or all time as a page of cards. A card is there only when there is something to say, so a quiet week has few and
a full year up to 24. Which ones there are is [your choice](#choosing-the-cards).

**Finding a period:**

- **Choose the kind** (Week, Month, Year, All time) at the top. Switching keeps the time you are looking at: a year leads to its December, a month to its year.
- **Go to the one before or after** with the arrows, or with ← and → on the keyboard. There are [more shortcuts](#keyboard-shortcuts).
- **Pick any other** by clicking the title. Periods without listens are dimmed.
- **From the overview,** click a day in the heatmap to open its week. On a touch screen, tap the day twice.

**When a period opens:** a week on the Monday after it, a month on the 1st of the next one. Until then it is marked as upcoming and says when it opens. A year opens on 25 December
as a preview up to today; the numbers are final from 1 January.

**Reading the cards:**

- **The percentages** compare with the whole period before, and in a year's preview with the same days of the year before. There are none when your listens don't reach back to
  the start of that period.
- **"So far"** marks a month or a year that isn't over, in a preview and in all time.
- **A bar chart** names its busiest bar. Point at another one, tap it, or use the arrow keys to read it.
- **A comeback** is an artist you hear again after at least six months.
- **A session** is listening without a break of 30 minutes.

What guests see of it is your choice: [What guests see](#what-guests-see). The exact rule of every card is in [ADR-0033](adr/0033-rewind-computation.md).

### Choosing the cards

**Settings › Rewind** lists the cards, each with the periods it can appear in and what guests get of it. The "?" beside a card shows an example. Clear the ones you don't want and
save:

- **It applies to everyone,** you and your guests, and to every period. All cards are on at first. "In numbers" always stays.
- **It removes the card, not the information.** Your longest streak, for example, is on the overview too. To keep something from guests, use
  [Settings › Guest access](#what-guests-see).
- **It takes effect** the next time a Rewind is loaded, and you can change it back at any time: nothing is deleted.

## Cover art

The top lists show album covers from the [Cover Art Archive](https://coverartarchive.org), for the releases ListenBrainz has matched your listens to.

- **An album** has the cover most of its listens name. **A track** has the cover of its most-played album that has one, **an artist** that of their own most-played
  such album, counted over your whole history. What has no cover shows its initials.
- **Covers come in as they are first shown,** two a second at most. So the first visit to a list can show initials for some entries. The
  next time the list refreshes, they have their covers.
- **If the archive can't be reached,** stored covers are still shown, and the others show initials until it is back. A cover that was asked for
  meanwhile can take 10 minutes longer.

When a cover is first needed, your server asks the archive for it by the release's MusicBrainz ID, and tells it Cassetta's name and version. It sends
nothing else, and visitors' browsers never contact the archive. **Settings › Cover art** turns covers off: then nothing is sent, and everyone
sees initials ([ADR-0022](adr/0022-cover-art.md)).

## What guests see

Anyone who can open the address and isn't signed in is a guest. A guest sees the overview, Rewind and [About](#which-version-you-have).
**Settings › Guest access** decides how much. The "?" beside a setting explains it, with an example of what guests see:

| Setting | Default for guests |
|---|---|
| Periods on the overview | Month, Year, All. Not Day, Week or Custom |
| Rewind: years, months, weeks, all time | The newest year and 5 before it, the newest month and 12 before it. A week or a month opens once it is over, a year on 25 December |
| Rewind: single days (plays per day, top days, exact dates) | Not shown |
| Rewind: listening habits (plays per hour and weekday) | Not shown |
| Custom ranges, if you allow them | Whole calendar months only, but however far back: Rewind's limits don't apply to them |
| Activity heatmap, and the dates of the longest streak | Shown |
| Entries per top list | 10. "Show more" raises it to 25 |

The server enforces these rules, not only the pages. Guests never see a hidden artist, also not in a credit or in a "feat." part
of a title. If hiding an artist leaves nothing of a title, a guest reads "Untitled track" or "Untitled release". The cover of
a hidden album, or of a hidden artist's album, is never sent to a guest; a name printed on another cover is a [known limit](../SECURITY.md#known-limits).

Your ListenBrainz username is never sent to a guest, on any page or in the API. It is in Settings › Account, for you.

In Rewind without "Single days", a guest reads a date as its week, if they may open that week, else as its month, if they may open that, else there is no date. The week that is still
running is named too where weeks are open to guests; where they are off, the running month is, if months are open. Its own Rewind still opens when it is over. The first and last
listen of a year, and which track was the 10,000th, are shown only to you.

Turning off Day, or Rewind's single days, doesn't make single days secret: they can be worked out by comparing other periods, and on the first day of a running week or month its
name is that exact day. This is a [known limit](../SECURITY.md#known-limits). If single days must stay private, close Rewind to guests.

**To keep your statistics to yourself,** clear every period there, Rewind's too, and the heatmap. Guests then read that the owner hasn't made any
statistics public.

## Themes

![The themes in Settings, each with its colors](images/themes.png)

**Settings › Appearance** has the colors of every page. "Automatic (system)" is light or dark as your system is; each other theme is always one of the two. A choice counts at once.

| | You, signed in | A guest |
|---|---|---|
| The choice and themes of their own | On the server: the same on every device, and in a [backup](#backing-up-and-restoring) | In their browser only |
| At the start | What this browser had before, until you choose for the first time | Automatic (system), whatever you have chosen |

**New theme** starts from the theme you have now. You set six colors; the others, for example the edges of buttons and the steps of the heatmap, are calculated from them.

- **The page keeps its colors until you save.** The sample at the top has the new ones. Reset goes back to where you started.
- **A text that is hard to read** (a contrast below 4.5 : 1) is a warning, and you can save it. One that nobody can read (below 3 : 1) can't be saved.
- **There can be 20,** and a name has up to 40 characters. The built-in themes can't be changed, but a new theme can start from any of them.

**Export** saves a theme as a small file, and **Import theme** opens such a file in the editor. It is only kept once you save it. Cassetta takes nothing from the file but the name and the six
colors, so a file from somebody else can't do anything but look bad.

If you change your theme on one device, another one shows the old colors for a moment the next time you open Cassetta there.

## Keyboard shortcuts

Press <kbd>?</kbd> on any page for a list of the shortcuts you have there. The button "Keyboard shortcuts" on the About page opens it too.

| On a computer | On a phone |
|---|---|
| ![The list of keyboard shortcuts over the overview](images/shortcuts.png) | <img src="images/shortcuts-phone.png" alt="The list of keyboard shortcuts on a phone, for a guest" width="220"> |

| Where | Key | What it does |
|---|---|---|
| On every page | <kbd>O</kbd> | Open the overview |
| On every page | <kbd>R</kbd> | Open Rewind |
| On every page | <kbd>S</kbd> | Open Settings |
| On every page | <kbd>A</kbd> | Open About |
| On every page | <kbd>?</kbd> | Show this list |
| Overview | <kbd>←</kbd> | Previous time frame |
| Overview | <kbd>→</kbd> | Next time frame |
| Rewind | <kbd>←</kbd> | Previous period |
| Rewind | <kbd>→</kbd> | Next period |
| Rewind | <kbd>Shift</kbd> + <kbd>←</kbd> | Shorter period, such as a month of a year |
| Rewind | <kbd>Shift</kbd> + <kbd>→</kbd> | Longer period, such as the month of a week |
| Settings | <kbd>←</kbd> | Previous section |
| Settings | <kbd>→</kbd> | Next section |
| Always, also when they are off | <kbd>Esc</kbd> | Close what is open |
| Always, also when they are off | <kbd>Enter</kbd> | Press the focused button, or send the form you are in |

The list, and the keys, have only what you can use. A guest who can't open Rewind has no shortcut for it.

- **The time frames** go from Day to All. The keys skip Custom, because it needs dates.
- **While you type,** while a dialog is open or a file is uploading, during the setup, or with Ctrl, Alt or Cmd held, no shortcut works. A chart, the heatmap or a group of choices keeps the arrow keys while it has the focus.
- **Letters go by what you type,** not by the key's place, so they work on every layout with Latin letters.
- **On a phone or tablet** they work with a connected keyboard.

**To turn them off,** clear "Keyboard shortcuts" in **Settings › Appearance**, for example if they get in the way of a screen reader or of voice control. It counts at once and only for you: when you are signed in, on every
device, and it is in a [backup](#backing-up-and-restoring). A guest's choice stays in their browser. Esc, Enter, Tab and the arrow keys inside a control always work.

A screen reader in its reading mode uses single letters and the arrow keys itself, so Cassetta doesn't get them. They work once you switch it to pass keys on to the page.

## Changes you haven't saved

If you leave a form in Settings with changes in it, Cassetta asks first, whether you click a link, press a key, go back or sign out. **Stay** keeps the form as it is; Esc does the same. **Discard changes** goes on without them.
The theme editor asks before it closes, also for a theme you have imported but not saved.

- **While a save is still running,** Cassetta waits for it and then goes on by itself. If that takes longer than a moment, it says so, and you can leave anyway.
- **Closing or reloading the tab:** the browser asks, in its own words. Phones often don't.
- **It doesn't ask** when your session has ended: what you hadn't saved is gone then.

## Changing the password

**Settings › Account** changes the admin password: enter the current one, then the new one twice (15 to 1,024 characters). All your other devices are signed out, and this browser stays signed in.

If you forgot the password, set a new one on the server with [`cassetta set-password`](deploy.md#the-admin-password).

## Which version you have

**About,** the last icon of the navigation, has Cassetta's version, what is new in it, and links to the source code and the license. Guests can open it too. What to do before an upgrade isn't there but
in the [CHANGELOG](../CHANGELOG.md).

| On a computer | On a phone |
|---|---|
| ![About, with what is new in a made-up version](images/about.png) | <img src="images/about-phone.png" alt="About on a phone, for a guest" width="220"> |

## The API

Everything the web app does goes through the API, described in [openapi.yaml](api/openapi.yaml). Errors are
`application/problem+json`; the types a client can act on are in [problems.md](api/problems.md). The examples use
`https://cassetta.example.org`.

**Sign in** once and keep the session cookie. Every request that changes something needs the header `X-Cassetta-CSRF: 1`. The
password is read from the terminal here, so it doesn't end up in your shell's history (it must not contain `"` or `\` in this example):

```bash
read -rsp 'Admin password: ' password
printf '{"password":"%s"}' "$password" | curl -c cookies.txt -H 'X-Cassetta-CSRF: 1' \
  -H 'Content-Type: application/json' --data @- https://cassetta.example.org/api/session
```

`cookies.txt` now signs in whoever has it: delete it when you are done.

**Import an export.** The answer is 202 with the import's address in `Location`; `GET` it to follow the progress and to read the
report. For another user's export, add `?confirmUsernameMismatch=true`.

```bash
curl -i -b cookies.txt -H 'X-Cassetta-CSRF: 1' -H 'Content-Type: application/zip' \
  -X POST -T listenbrainz_export.zip https://cassetta.example.org/api/imports
```

**Start a sync.** The mode is `incremental`, `full` or `range` (with `from` and `to` as RFC 3339 times). It answers like an import.
`GET /api/syncs` lists the latest runs. While another job runs, the answer is 409.

```bash
curl -i -b cookies.txt -H 'X-Cassetta-CSRF: 1' -H 'Content-Type: application/json' \
  -d '{"mode":"incremental"}' https://cassetta.example.org/api/syncs
```

**Back up and restore.** The backup is sent while it is made, so check that `curl` ends without an error: a part of one can't be restored. The restore
replaces everything, answers 202, and `GET /api/restore` says how far it is. For another user's backup, add
`&confirmUsernameMismatch=true`.

```bash
curl -f -b cookies.txt -o cassetta-backup.zip https://cassetta.example.org/api/backup
curl -i -b cookies.txt -H 'X-Cassetta-CSRF: 1' -H 'Content-Type: application/zip' \
  -X POST -T cassetta-backup.zip 'https://cassetta.example.org/api/restore?confirmReplace=true'
```

**Read statistics.** `/api/stats/` has `top-artists`, `top-tracks`, `top-releases` (with `limit` and `offset`), `heatmap`, `totals`
and `streaks`. Each takes a timeframe:

| `timeframe` | With | Example |
|---|---|---|
| `all-time`, `last-24-hours`, `last-7-days`, `last-30-days`, `last-365-days` | | `timeframe=last-30-days` |
| `year`, `month`, `week`, `day` | `anchor` | `timeframe=month&anchor=2025-03`, `timeframe=week&anchor=2025-W09` |
| `custom` | `from`, `to` | `timeframe=custom&from=2025-01-01&to=2025-03-31` |

```bash
curl 'https://cassetta.example.org/api/stats/top-artists?timeframe=year&anchor=2025&limit=10'
```

**Read Rewind.** `/api/rewind/` takes a year (`2025`), a month (`2025-03`), an ISO week (`2025-W14`) or `all`, and answers with the cards of that
period: totals and how they changed, top lists, discoveries, comebacks, milestones and more. A card with nothing to show is left out, and so is one that is switched off. `GET /api/rewind` lists
the periods you may open and which of them have listens.

A week and a month are there once they are over. A year is there from 25 December, as a preview up to today (`preview` and `until` say so) that changes every day; from 1 January
it is final. `upcoming` names the one that is still running, with the day it opens.

```bash
curl 'https://cassetta.example.org/api/rewind/2025'
```

Each entry of a top list has a `cover`: the addresses of a `small` (250 pixels) and a `large` one (500), to load as they are, or `null`. They are signed
and can't be made up. An address answers 404 when there is no cover to show right now.

Without a session this is a guest's request: a period guests may not use answers 403. `GET /api/viewer` says what the caller
may use.
