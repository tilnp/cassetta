# Changelog

What changes for the people who run or use Cassetta. The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

Themes, keyboard shortcuts, and a shorter installation: no password hash to make, no variable to fill in.

**Before you upgrade:**

- **The admin password moves into the database.** Leave `CASSETTA_ADMIN_PASSWORD_HASH`, or its `_FILE` form, as it is for the first start of this version, and don't change the password in the
  same step. Cassetta takes the password over, and you stay signed in. After that start, remove the variable: it isn't used any more, and Cassetta warns about it at each start.
- **Without the variable, or with another password's hash in it,** the first start of this version is refused, and nothing is changed. The log says how to go on, and so does
  [the deploy guide](docs/deploy.md#cassetta-doesnt-start-no-admin-password).
- **From then on you change the password in Settings › Account,** or with `cassetta set-password` if you forgot it ([how](docs/deploy.md#the-admin-password)). A new hash in the variable does nothing.
- **For scripts:** the command `hash-password` is gone.
- **Going back to 0.6 keeps your current data,** but 0.6 needs the variable again. If you removed it, make a new hash with 0.6's own `hash-password`
  ([how](docs/deploy.md#going-back-to-an-older-version)). When you upgrade again, the password you had set on this version counts.
- **0.6 and older can't restore a backup made by this version,** because it holds your themes and your choice for the keyboard shortcuts. Keep one made by 0.6 until you are sure that you stay. This version restores backups made by 0.3 and newer.
- **The database files become readable by Cassetta's own user only.** If a script of yours reads them as another user, run it as root or use a [backup](docs/deploy.md#backups).
- **Change the image's tag** to `0.7`, in your `docker` commands or in `compose.yaml`. The tag `0.6` stays with the old version.

### Added

- **Themes.** Settings › Appearance has eleven built-in ones instead of the switch for light and dark: the two you know and Midnight, Violet, Moss, Rose, Graphite, Sand, Mint and two with high contrast. "Automatic (system)"
  still follows your system. The light or dark you had chosen stays.
- **Themes of your own,** up to 20. Choose six colors with a sample beside them; Cassetta calculates the rest, and warns you when a text gets hard to read. You can export a theme as a file and import it elsewhere.
- **Your theme follows you** to every device you sign in on, and is in the backup. Guests choose their own, which stays in their browser; they never see yours.
- **Keyboard shortcuts.** `O`, `R`, `S` and `A` open the overview, Rewind, Settings and About. The left and right arrow keys change the overview's time frame and the section in Settings, as they
  do the period in Rewind, where Shift with them changes the kind of period. `?` shows them all, and so does a button on the About page ([guide](docs/usage.md#keyboard-shortcuts)).
- **A switch to turn the shortcuts off** in Settings › Appearance, for you and, separately, for each guest in their browser. They are on at first. Off, Rewind's left and right are off too.
- **Cassetta asks before you lose changes in Settings.** Leave a form that you haven't saved, by a link, a key, Back or signing out, and you can stay or discard them. The theme editor asks too, and so
  does the browser before it closes the tab ([guide](docs/usage.md#changes-you-havent-saved)).
- **Set the admin password in the browser.** A new installation writes a one-time setup code to its log. The setup page asks for it and for a password, then for your ListenBrainz username or a
  backup, as before. Without the code nobody else can take over a new installation. Over plain HTTP the page warns you before you type anything.
- **Change the password in Settings › Account.** Enter the current one and a new one: all other devices are signed out, and this browser stays signed in. Wrong passwords there are slowed down
  together with failed sign-ins.
- **An About page,** for you and your guests, with its own icon after Settings. It has what Settings › Info had, and what is new in the version you run. Your old bookmark of
  Settings › Info leads there.
- **A little movement.** The overview's and Rewind's large numbers count up when you open the page, the squares of the activity heatmap appear week after week, and the custom range slides in.
  Nothing waits for it, and it is off when your system asks for reduced motion.
- **`cassetta set-password`** sets a new password, also while Cassetta runs, and signs everybody out. It is the way back if you forgot it.
- **In the API:** `POST /api/setup/password`, `PUT /api/settings/password`, and `passwordNeeded` and `secureCookies` in `GET /api/setup`. For the admin's
  themes `GET` and `POST /api/settings/themes`, `PUT` and `DELETE /api/settings/themes/{themeId}`, and `PUT /api/settings/theme`; for the keyboard shortcuts `GET` and `PUT /api/settings/keyboard-shortcuts`.

### Changed

- **A page that crashes** says so and offers to load it again. Before, the screen went blank.
- **Undoing a restore with `before-restore.db` also brings back the password of that time.** The guide has [a step for it](docs/deploy.md#undoing-a-restore).
- **Starting over with an empty database** asks for a setup code and a new password.

### Fixed

- **Syncs no longer fail at once when ListenBrainz sends a web page instead of listens,** as it often does at the moment, most likely to check for a browser. Cassetta asks again, up to 10 times
  with growing waits. If a sync still fails, Settings says so more clearly, and the log line `sync failed` has a `reason`
  ([#188](https://github.com/tilnp/cassetta/issues/188)).

### Removed

- **`CASSETTA_ADMIN_PASSWORD_HASH`** as a setting, and the command `hash-password`.

## [0.6.0] - 2026-12-29

Guest access without calendar periods in the API, and Settings that no longer undo a change made in another tab or on another device.

**Before you upgrade:**

- **Guests get no calendar periods from the API any more:** no single year, month, week or day in `/api/stats/*`. If someone uses your API without signing in, for example for a widget, only
  the last 24 hours, 7, 30 and 365 days, all time and custom ranges remain, as far as you allow them. The pages stay the same, and so does what guests may open in Rewind.
- **For scripts that use the API:** `PUT /api/settings/guest-access` answers 400 if `timeframes` has `year`, `month`, `week` or `day`. A settings page that was opened before the upgrade may
  need a reload before it can save the guest access. From 0.3 or older, the request also needs `rewind`, as since 0.4.
- **Going back to 0.5, 0.4 or 0.3 keeps your current data** ([how](docs/deploy.md#going-back-to-an-older-version)). If you haven't saved the guest access on this version, the older one's API
  answers guests the calendar periods you allowed before. 0.4 shows every card of Rewind again, also those you switched off.
- **0.5 restores backups made by this version. 0.4 and 0.3 can't.** This version restores backups made by 0.3, 0.4 and 0.5.
- **From 0.4 or older,** read [the notes for 0.5.0](CHANGELOG.md#050---2026-12-28) too: guests read slightly more in Rewind's dates right after the upgrade, unless you close weeks and months to
  them first.
- **From 0.3 or older,** read [the notes for 0.4.0](CHANGELOG.md#040---2026-12-27) as well: guests may see Rewind right after the upgrade. Each of year, month and week that you allow them under
  "Rewind periods" opens that Rewind to them, as it did in 0.4.
- **Change the image's tag** to `0.6`, in your `docker` commands or in `compose.yaml`. The tag `0.5` stays with the old version.

### Removed

- **"Overview: calendar periods"** in Settings › Guest access. It only decided what the API answered guests, however far back, also where you had limited Rewind to a few months. What guests may
  see of a year, a month or a week is now only under "Rewind". Custom ranges stay, off by default: they are whole calendar months, however far back, and Rewind's limits don't apply to them
  ([known limit](SECURITY.md#known-limits)).

### Fixed

- **Tabs of the same browser follow a sign-in or sign-out at once.** Until now, a guest's page in another tab could keep showing statistics it had loaded while you were signed in, for up to a minute after you
  signed out. An open admin page now also turns to the guest's view as soon as you sign out in another tab.
- **Settings: a save no longer undoes what you changed in another tab or on another device.** Guest access, Sync schedule, Cover art and Timezone show the stored settings as soon as the page has read
  them again, and keep only the choices you haven't saved yet, as Settings › Rewind already did.
- **Saving the timezone that is already set does nothing.** It used to compute every listen's local time again, and then every statistic.

## [0.5.0] - 2026-12-28

Choose which cards Rewind has, and dialogs that keep the page behind them still.

**Before you upgrade:**

- **Every card of Rewind stays on** until you switch one off.
- **Guests read slightly more in Rewind's dates right after the upgrade:** the week or month that is still running, if weeks or months are open to them
  ([known limit](SECURITY.md#known-limits)). If you don't want that, turn off both Week and Month under "Rewind" in Settings › Guest access before you upgrade. That closes those
  Rewinds to guests too.
- **Going back to 0.4 keeps your current data,** but shows every card of Rewind again, to guests within what Settings › Guest access allows them
  ([how](docs/deploy.md#going-back-to-an-older-version)). Your choice is kept for when you upgrade again.
- **0.4 can't restore a backup made by this version.** This version restores backups made by 0.3 and 0.4, with every card on.
- **From 0.3 or older,** read [the notes for 0.4.0](CHANGELOG.md#040---2026-12-27) too: guests may see Rewind right after the upgrade.
- **Change the image's tag** to `0.5`, in your `docker` commands or in `compose.yaml`. The tag `0.4` stays with the old version.

### Added

- **Choose the cards of Rewind,** in Settings › Rewind ([how](docs/usage.md#choosing-the-cards)). A card you switch off is gone for you and for guests, in every period.
  - Each card says in which periods it can appear and what guests get of it.
  - The "?" beside a card shows an example with made-up numbers.
- **In the API:** `GET /api/settings` has `rewindCards`, and `PUT /api/settings/rewind-cards` changes which cards are off.

### Changed

- **Rewind: the cover wall comes before the top artists,** right after "In numbers", and is first in Settings › Rewind too.
- **Guests read the week or month that is still running in Rewind's dates:** the week if they may open weeks, else the month if they may open months. "200,000 minutes" reached
  this December says "December 2026", where it had no date until January. Its own Rewind still opens when it is over. On the first day of that week or month, guests read the exact
  day, and where weeks are open to them they can sometimes work out other days too ([known limit](SECURITY.md#known-limits)).

### Fixed

- **The page behind an open dialog no longer scrolls or shifts,** in "Show more", the help in Settings and "Restore a backup". When the dialog closes, the page is where you left it.
  Only a restore that has started may scroll the page, to show its progress.
- **A long dialog scrolls with the keyboard** in every browser: press Tab once, then Space, Page Down, the arrows or End.
- **Settings could show the old values again** right after a save.

## [0.4.0] - 2026-12-27

Rewind: a week, a month, a year or all time as a page of cards.

**Before you upgrade:**

- **Guests may see Rewind right after the upgrade.** What they may open is a new setting, filled once from the calendar periods you allow them now: each of year, month and week
  that is on opens that Rewind to them, 5 years, 12 months or 4 weeks back. Year and month are on by default. To start with Rewind closed to guests, clear Year, Month and Week
  under "Rewind periods" in Settings › Guest access before you upgrade. You can change it at any time afterwards.
- **0.3 can't restore a backup made by 0.4.** 0.4 restores backups made by 0.3. To be able to go back to the data from before the upgrade,
  [copy the database first](docs/deploy.md#upgrading), or keep a backup made by 0.3.
- **Going back to 0.3 keeps your current data:** the database isn't migrated, so 0.3 also starts on one that 0.4 has used
  ([how](docs/deploy.md#going-back-to-an-older-version)).
- **From 0.2 or older,** read [the notes for 0.3.0](CHANGELOG.md#030---2026-12-25) too.
- **Change the image's tag** to `0.4`, in your `docker` commands or in `compose.yaml`. The tag `0.3` stays with the old version.

### Added

- **Rewind:** totals against the period before, top lists, a wall of covers, discoveries, comebacks, milestones, sessions and more ([how](docs/usage.md#rewind)).
  - **Periods:** a week opens on the Monday after it, a month on the 1st of the next one. All time is always there.
  - **The year's preview:** a year opens on 25 December, with the numbers up to today against the same days of the year before. They are final from 1 January.
  - **From the heatmap:** a click on a day opens its week. The button beside "Activity" says so.
- **Guest access to Rewind,** in Settings › Guest access ([what guests see](docs/usage.md#what-guests-see)):
  - **Years, months, weeks and all time,** each on or off, and how many years, months or weeks back guests may go.
  - **Single days:** plays per day, the top days and exact dates. Off by default.
  - **Listening habits:** plays per hour and weekday. Off by default.
- **Help in Settings › Guest access:** the "?" beside a setting explains it. For single days, listening habits and the heatmap it also shows what guests see, with made-up
  numbers.
- **Rewind in the API:** `GET /api/rewind` lists the periods, and `GET /api/rewind/{period}` answers with the cards ([how](docs/usage.md#the-api)).

### Changed

- **For scripts that use the API:** `PUT /api/settings/guest-access` now needs the member `rewind`, and answers 400 without it.
- "Rewind periods" in Settings › Guest access is now called "Overview: calendar periods". These periods are what the API answers guests. Rewind has its own settings.
- The overview's totals are computed in advance after a start and after a change of the timezone too, so the first visit doesn't wait for them.

### Fixed

- After signing in on a slow device, the sign-in form could stay open as if nothing had happened.
- On narrow phones, a long current streak and the heatmap's legend didn't fit beside each other.
- With the heatmap focused, keyboard shortcuts such as Alt+← now reach the browser.

## [0.3.0] - 2026-12-25

Backups, made while Cassetta runs, and restoring them.

**Before you upgrade:**

- **Copy the database first** ([how](docs/deploy.md#upgrading)). 0.2 and older can't restore a backup, so the copy is what puts your data from before the
  upgrade [back on them](docs/deploy.md#going-back-to-an-older-version).
- **From 0.2 the database isn't migrated:** 0.3.0 uses the same schema, so 0.2.0 also starts on a database that 0.3.0 has used. From 0.1 it is migrated, and
  [the notes for 0.2.0](CHANGELOG.md#020---2026-12-25) apply too.
- **Change the image's tag** to `0.3`, in your `docker` commands or in `compose.yaml`. The tag `0.2` stays with the old version.

### Added

- **Backups:** Settings › Data › Download a backup, or `docker exec cassetta /cassetta backup > cassetta-backup.zip`, also
  [every night](docs/deploy.md#a-backup-every-night). It holds your listens, settings and sync history, but no password and no session. Keep it private.
- **Restoring:** in Settings › Data, or on the setup page of an empty installation. It replaces everything, and only once the whole backup has been checked.
  - **Safety copy:** the replaced database stays on the volume as `before-restore.db`, so that a restore can be [undone](docs/deploy.md#undoing-a-restore).
  - **Disk space:** a restore needs up to four times the database's size free, or it is refused ([more](docs/deploy.md#restoring-a-backup)). Afterwards the safety
    copy stays, until you delete it or the next restore replaces it.
  - **Syncs:** one that starts right after a restore uses the restored account, not the one from before.
- From this version on, a backup is also a way [back to an older version](docs/deploy.md#going-back-to-an-older-version), down to 0.3.

### Changed

- When an upload or a sync is refused because another job runs, the message now names every kind of job that can be the reason.

## [0.2.0] - 2026-12-25

Album covers in the top lists.

**Before you upgrade from 0.1:**

- **Copy the database first** ([how](docs/deploy.md#upgrading)). 0.2.0 migrates it to a new schema when it first starts. After that, 0.1.0 refuses to start on
  it, so the copy is the only way [back to 0.1.0](docs/deploy.md#going-back-to-an-older-version).
- **Change the image's tag** from `0.1` to `0.2`, in your `docker` commands or in `compose.yaml`. The tag `0.1` stays with the old version.
- **Your server connects to a new service,** the Cover Art Archive. If you don't want that, see below.

### Added

- Album covers in the top lists, from the [Cover Art Archive](https://coverartarchive.org). Covers of the listens you already have appear without a new import.
  - **New outgoing connections:** your server connects over HTTPS to `coverartarchive.org`, `archive.org` and subdomains of `archive.org`. It sends a release's
    MusicBrainz ID and Cassetta's name and version, nothing else. Visitors' browsers never contact the archive.
  - **To switch covers off,** sign in and use Settings › Cover art. They are on by default. Once they are off, nothing is sent and everyone sees initials
    ([more](docs/usage.md#cover-art)). To keep the first request from being sent at all, block these hosts in your firewall before the upgrade: everything else
    still works.
  - **Disk space:** up to 512 MiB in `/data/cache/art`.
- `cassetta rotate-art-key` makes every address of a cover given out so far invalid.
- The API's top lists have the addresses of each entry's cover, and `GET /api/art/{kind}/{id}` answers them.

### Fixed

- What another server sends without being asked no longer gets into the log. When ListenBrainz sent something on a connection that was not in use, the
  start of it was logged. Now the log only says that it happened.

## [0.1.0] - 2026-12-24

The first release.

### Added

- Import of a ListenBrainz export, as often as you like: only new listens are added, and a report says what was rejected and why.
- Sync with ListenBrainz: on a schedule, by hand, or in full to follow deletions there.
- The overview: totals, streaks, an activity heatmap, and top artists, albums and tracks for the last day, week, month or year, all time or a
  custom range.
- Songs counted across their releases, and plays counted for every credited artist.
- Sign-in for one admin. Guests see what the admin allows: which periods, the heatmap, how long the top lists are.
- Light and dark theme, and a layout for phones.
- One Docker image for amd64 and arm64, with health checks and `cassetta check` for the database.
- Guides for [using](docs/usage.md) and [running](docs/deploy.md) Cassetta.

[Unreleased]: https://github.com/tilnp/cassetta/compare/v0.6.0...main
[0.6.0]: https://github.com/tilnp/cassetta/releases/tag/v0.6.0
[0.5.0]: https://github.com/tilnp/cassetta/releases/tag/v0.5.0
[0.4.0]: https://github.com/tilnp/cassetta/releases/tag/v0.4.0
[0.3.0]: https://github.com/tilnp/cassetta/releases/tag/v0.3.0
[0.2.0]: https://github.com/tilnp/cassetta/releases/tag/v0.2.0
[0.1.0]: https://github.com/tilnp/cassetta/releases/tag/v0.1.0
