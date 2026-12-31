# Cassetta

Your [ListenBrainz](https://listenbrainz.org) history as a statistics page on your own server. Cassetta imports your ListenBrainz
export, keeps up with new listens and shows what you listened to, in any period. You decide how much of it visitors see.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
  <img src="docs/images/overview-light.png" alt="The overview: total plays, listening time and streaks, a year's activity as a heatmap, and the top artists, albums and tracks">
</picture>

> **Status: released, and young.** What is listed below works and is tested. Until 1.0.0 a new minor version, such as 0.6, may break something;
> the [changelog](CHANGELOG.md) says what.

## What it does

- **Your whole history.** Upload the ListenBrainz export as it is. Uploading it again adds only what is new.
- **Stays up to date.** Fetches new listens from ListenBrainz every few hours, or when you ask.
- **Any period.** The last day, week, month or year, all time, or any two dates: totals, streaks, an activity heatmap, and top artists,
  albums and tracks.
- **Rewind.** A week, a month, a year or all time as a page of cards: what you discovered, who came back, what you had on repeat, which milestones
  you reached, and how it compares with the time before.
- **Songs, not database rows.** The single and the album version of a song count as one track, and a song by two artists counts for both.
- **Public or private.** Anyone with the address can be a guest. You choose which periods and which Rewinds guests see, whether they see the heatmap, or
  that they see nothing. The server enforces it.
- **With covers.** Album covers come from the [Cover Art Archive](https://coverartarchive.org) through your server, so visitors' browsers never
  contact it. One switch turns them off.
- **Your data stays yours.** A backup is one click or one command, while Cassetta runs, and a restore puts it back on any server.
- **In your colors.** Eleven themes, light, dark and with high contrast, or your own with an editor that checks how well it reads. Guests choose their own.
- **Quick with a keyboard.** A letter opens each page, the arrow keys change the period, and `?` shows [all shortcuts](docs/usage.md#keyboard-shortcuts). One switch turns them off.
- **Small.** One container and one SQLite file, for one ListenBrainz user. It connects to ListenBrainz and the Cover Art Archive, and nothing else.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/rewind-dark.png">
  <img src="docs/images/rewind-light.png" alt="A year's Rewind: its plays and minutes against the year before, the top artists, albums and tracks, and a wall of album covers">
</picture>

| Top tracks | Guest access | On a phone |
|---|---|---|
| ![The 25 top tracks in a dialog](docs/images/top-tracks.png) | ![The settings for what guests see](docs/images/guest-access.png) | <img src="docs/images/overview-phone.png" alt="The overview on a phone" width="220"> |

The screenshots show made-up listens.

**Planned next:** Cassetta as an app on your phone. The
[milestones](https://github.com/tilnp/cassetta/milestones) say what comes in which version.

## Quick start

This runs Cassetta on your own computer, to try it. You need Docker, on an amd64 or arm64 machine. To put it on a server, follow [docs/deploy.md](docs/deploy.md) instead.

> **These steps are for version 0.7, which isn't released yet.** For 0.6 follow [its own quick start](https://github.com/tilnp/cassetta/blob/v0.6.0/README.md#quick-start).

1. Start it, with [your timezone](https://en.wikipedia.org/wiki/List_of_tz_database_time_zones):

   ```bash
   docker run -d --name cassetta -p 127.0.0.1:8080:8080 -v cassetta-data:/data \
     -e CASSETTA_TIMEZONE=Europe/Ljubljana ghcr.io/tilnp/cassetta:0.7
   ```

2. Get the setup code from its log. If there are several, the last one counts:

   ```bash
   docker logs cassetta 2>&1 | grep setupCode
   ```

3. **Without HTTPS this works only at `http://localhost:8080`, in Chrome or Firefox.** In Safari, or at any other address, the next page load
   signs you out. [Signing in needs HTTPS](docs/deploy.md#before-you-start) has the ways out.

4. Open <http://localhost:8080>, enter the code and choose an admin password of at least 15 characters. Then enter your ListenBrainz username, and upload your export under
   Settings › Data. [docs/usage.md](docs/usage.md#first-run) continues from here.

To remove it all again, with its data: `docker rm -f cassetta`, then `docker volume rm cassetta-data`.

## Documentation

| For | Read |
|---|---|
| Using it, and its API | [docs/usage.md](docs/usage.md), [docs/api/openapi.yaml](docs/api/openapi.yaml) |
| Running it on a server | [docs/deploy.md](docs/deploy.md): HTTPS, settings, backups and restores, upgrades |
| How it is built | [docs/architecture.md](docs/architecture.md), [docs/schema.md](docs/schema.md), [docs/design.md](docs/design.md), the [decisions](docs/adr/README.md) |
| What is done and what comes next | [CHANGELOG.md](CHANGELOG.md), the [milestones](https://github.com/tilnp/cassetta/milestones) |

## Contributing and security

[CONTRIBUTING.md](CONTRIBUTING.md) explains the setup and how changes get in, [docs/testing.md](docs/testing.md) the tests. Report a weakness as
[SECURITY.md](SECURITY.md) says, not in an issue. [CHANGELOG.md](CHANGELOG.md) lists what changed.

## License

[MIT](LICENSE). The licenses of the code Cassetta ships with are listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)
([ADR-0031](docs/adr/0031-license-and-third-party-notices.md)).
