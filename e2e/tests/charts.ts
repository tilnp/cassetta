import type { Route } from "@playwright/test";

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
