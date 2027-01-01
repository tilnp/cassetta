import type { Page, Route } from "@playwright/test";

// Made-up top lists, for the specs that need more than the three listens of the import.

// fakeTracks is a chart of 60 tracks, each with a two-artist credit (the sub-line every row has).
export async function fakeTracks(route: Route) {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const tracks = Array.from({ length: limit }, (_, i) => ({
    rank: i + 1,
    id: i + 1,
    name: `Track ${String(i + 1)}`,
    plays: 100 - i,
    durationMs: 0,
    artist: { id: 1, name: "Artist 1" },
    credit: [
      { id: 1, name: "Artist 1" },
      { id: 2, name: "Artist 2" },
    ],
  }));
  await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 60, tracks } });
}

// fakeReleases is a chart of 60 albums, each with its album artist (the sub-line every row has).
export async function fakeReleases(route: Route) {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const releases = Array.from({ length: limit }, (_, i) => ({
    rank: i + 1,
    id: i + 1,
    name: `Album ${String(i + 1)}`,
    plays: 100 - i,
    durationMs: 0,
    artist: { id: 1, name: "Album Artist" },
    compilation: false,
  }));
  await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 60, releases } });
}

// artistsOf is a chart of total artists (fakeArtists: 60).
export const artistsOf = (total: number) => async (route: Route) => {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const offset = Number(url.searchParams.get("offset") ?? "0");
  const artists = Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) => {
    const rank = offset + i + 1;
    return { rank, id: rank, name: `Artist ${String(rank)}`, plays: 100 - rank, durationMs: 0 };
  });
  await route.fulfill({
    json: { timeframe: { kind: "all-time" }, total, artists },
  });
};

export const fakeArtists = artistsOf(60);

// loud answers the overview with the largest numbers a long history can have, every third name far too long for its place.
export async function loud(page: Page) {
  const timeframe = { kind: "all-time", first: null, last: null };
  const name = (what: string, i: number) =>
    `${what} ${String.fromCharCode(64 + i)}${i % 3 === 1 ? " and the Orchestra of Everything That Never Fits" : ""}`;
  const entries = Array.from({ length: 25 }, (_, i) => {
    const artist = { id: i + 1, name: name("Artist", i + 1) };
    return { rank: i + 1, id: i + 1, plays: 1_234_567, durationMs: 0, artist };
  });
  const artists = entries.map(({ artist, ...e }) => ({ ...e, name: artist.name }));
  const releases = entries.map((e) => ({ ...e, name: name("Album", e.id), compilation: false }));
  const tracks = entries.map((e) => ({ ...e, name: name("Track", e.id), credit: [e.artist] }));
  const answers: Record<string, (limit: number) => object> = {
    totals: () => ({
      plays: 1_234_567,
      durationMs: 207_407_340_000, // 3,456,789 minutes
      artists: 123_456,
      releases: 234_567,
      tracks: 345_678,
    }),
    streaks: () => ({
      longest: { days: 1234, first: "2022-09-28", last: "2026-02-12" },
      current: { days: 1234, first: "2022-09-28", last: "2026-02-12" },
      activeDays: 7300,
      averageDailyPlays: 1234.5,
    }),
    "top-artists": (limit) => ({ total: 60, artists: artists.slice(0, limit) }),
    "top-releases": (limit) => ({ total: 60, releases: releases.slice(0, limit) }),
    "top-tracks": (limit) => ({ total: 60, tracks: tracks.slice(0, limit) }),
  };
  await page.route(/\/api\/stats\//, async (route) => {
    const url = new URL(route.request().url());
    const answer = answers[url.pathname.split("/").at(-1) ?? ""];
    if (!answer) return route.continue();
    const limit = Number(url.searchParams.get("limit") ?? "10");
    await route.fulfill({ json: { timeframe, ...answer(limit) } });
  });
}
