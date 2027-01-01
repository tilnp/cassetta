import { expect, type Page } from "@playwright/test";

import type { components } from "../../web/src/api/schema";
import { signIn } from "./helpers";

// A made-up 2025 with every card Rewind has, for its layout: the imported export's three listens give only a few. Every third name
// is far too long for its place. No name has a digit: a digit is a figure, and a figure is never cut (cut.ts).

type Schemas = components["schemas"];

const LONG = " and the Orchestra of Everything That Never Fits Into a Single Line";
const named = (what: string, i: number) =>
  `${what} ${String.fromCharCode(64 + i)}${i % 3 === 0 ? LONG : ""}`;
const range = (n: number) => Array.from({ length: n }, (_, i) => i + 1);
const two = (n: number) => String(n).padStart(2, "0");

const cover = { small: "/api/art/made-up", large: "/api/art/made-up" };
const artist = (i: number) => ({
  id: i,
  name: named("Artist", i),
  cover: i % 2 === 0 ? cover : null,
});
const track = (i: number) => {
  const { id, name } = artist(i);
  return {
    id: i,
    name: named("Track", i),
    artist: { id, name },
    credit: [{ id, name }],
    cover: null,
  };
};
const release = (i: number) => {
  const { id, name } = artist(i);
  return { id: i, name: named("Album", i), artist: { id, name }, compilation: false, cover };
};
const counted = (i: number) => ({ rank: i, plays: 90_000 - i * 1000, durationMs: 9e9 - i * 1e6 });
const reached = (i: number) => ({ plays: 100_000 - i * 1000, date: `2025-0${String(i)}-28` });

export const year: Schemas["Rewind"] = {
  period: {
    address: "2025",
    kind: "year",
    first: "2025-01-01",
    last: "2025-12-31",
    until: null,
    preview: false,
  },
  main: {
    plays: 123_456,
    durationMs: 23_456_789_000,
    artists: 12_345,
    releases: 23_456,
    tracks: 34_567,
    daysActive: 365,
    change: {
      with: "2024",
      sameDays: false,
      plays: 12,
      durationMs: -8,
      artists: 0,
      releases: 140,
      tracks: 7,
      daysActive: null,
    },
  },
  topArtists: {
    artists: range(5).map((i) => ({ ...artist(i), ...counted(i) })),
    share: 0.42,
    since: "2019-02-03",
  },
  topReleases: range(5).map((i) => ({ ...release(i), ...counted(i) })),
  topTracks: range(5).map((i) => ({ ...track(i), ...counted(i) })),
  coverWall: range(18).map(release),
  breakdown: {
    by: "month",
    bars: range(12).map((i) => ({
      of: `2025-${two(i)}`,
      plays: 1000 * i,
      durationMs: 2e8 * i,
      track: track(i),
    })),
  },
  discoveries: {
    artists: 321,
    releases: 432,
    tracks: 6543,
    find: { artist: artist(3), plays: 4321 },
    top: range(5).map((i) => ({ artist: artist(i), plays: 4000 - i })),
  },
  climbers: {
    in: range(5).map((i) => ({ artist: artist(i), now: i, was: i + 10 })),
    out: range(3).map((i) => ({ artist: artist(i + 5), now: i + 20, was: i })),
  },
  clock: { hours: range(24).map((i) => i * 100), peak: 23 },
  weekdays: { days: range(7).map((i) => i * 1000), peak: 6 },
  onRepeat: { track: track(3), week: "2025-W22", plays: 1163 },
  comebacks: range(3).map((i) => ({
    artist: artist(i),
    last: `2020-0${String(i)}-01`,
    back: `2025-0${String(i)}-20`,
    months: 60,
  })),
  milestones: {
    plays: range(4).map((i) => ({
      plays: i * 50_000,
      date: `2025-0${String(i)}-11`,
      track: track(i),
    })),
    minutes: range(3).map((i) => ({ minutes: i * 100_000, date: `2025-0${String(i)}-12` })),
  },
  topDays: {
    days: range(3).map((i) => ({
      date: `2025-1${String(i - 1)}-2${String(i)}`,
      plays: 400 - i,
      durationMs: 4e7,
    })),
    streak: { days: 365, first: "2025-01-01", last: "2025-12-31" },
  },
  duo: { artists: [artist(3), artist(6)], plays: 4343 },
  diversity: { top: 10, share: 0.65, playedOnce: 4321 },
  artistMilestones: range(3).map((i) => ({ artist: artist(i), ...reached(i) })),
  releaseMilestones: range(3).map((i) => ({ release: release(i), ...reached(i) })),
  trackMilestones: range(3).map((i) => ({ track: track(i), ...reached(i) })),
  deepDives: range(5).map((i) => ({ release: release(i), tracks: 20 - i })),
  loyal: { artists: range(10).map(artist), count: 12, parts: 12 },
  binge: { artist: artist(3), date: "2025-06-09", plays: 111 },
  session: { date: "2025-01-09", plays: 272, seconds: 61_482 },
  bookends: {
    first: { at: "2025-01-01T07:00:37", track: track(3) },
    last: { at: "2025-12-31T23:59:59", track: track(6) },
  },
};

// loud is the same year with the largest numbers a long history can have, so the widest figures.
export const loud: Schemas["Rewind"] = {
  ...year,
  main: {
    plays: 1_234_567,
    durationMs: 207_407_340_000, // 3,456,789 minutes
    artists: 123_456,
    releases: 234_567,
    tracks: 345_678,
    daysActive: 7300,
    change: {
      with: "2024",
      sameDays: true,
      plays: 1234,
      durationMs: -99,
      artists: 1234,
      releases: 1234,
      tracks: 1234,
      daysActive: 1234,
    },
  },
  topArtists: {
    artists: range(5).map((i) => ({ ...artist(i), ...counted(i), plays: 234_567 })),
    share: 0.999,
    since: "2019-W38",
  },
  topReleases: range(5).map((i) => ({ ...release(i), ...counted(i), plays: 234_567 })),
  topTracks: range(5).map((i) => ({ ...track(i), ...counted(i), plays: 234_567 })),
  discoveries: {
    artists: 12_345,
    releases: 23_456,
    tracks: 123_456,
    find: { artist: artist(3), plays: 23_456 },
    top: range(5).map((i) => ({ artist: artist(i), plays: 23_456 })),
  },
  onRepeat: { track: track(3), week: "2025-W40", plays: 4848 },
  milestones: {
    plays: [{ plays: 1_000_000, date: "2025-W38", track: null }],
    minutes: [{ minutes: 3_000_000, date: "2025-W38" }],
  },
  topDays: {
    days: range(3).map((i) => ({ date: `2025-09-2${String(i)}`, plays: 1234, durationMs: 4e7 })),
    streak: { days: 7300, first: "2005-09-28", last: "2025-09-28" },
  },
  duo: { artists: [artist(3), artist(6)], plays: 123_456 },
  diversity: { top: 10, share: 0.999, playedOnce: 123_456 },
  artistMilestones: range(3).map((i) => ({ artist: artist(i), plays: 100_000, date: "2025-W38" })),
  releaseMilestones: range(3).map((i) => ({
    release: release(i),
    plays: 100_000,
    date: "2025-W38",
  })),
  trackMilestones: range(3).map((i) => ({ track: track(i), plays: 100_000, date: "2025-W38" })),
  deepDives: range(5).map((i) => ({ release: release(i), tracks: 1234 })),
  loyal: { artists: range(10).map(artist), count: 10, parts: 12 },
  binge: { artist: artist(3), date: "2025-W38", plays: 1234 },
  session: { date: "2025-W38", plays: 1234, seconds: 86_340 + 86_400 },
};

const months = range(12).map((i) => `2025-${two(13 - i)}`);

// periods is what the admin may open while 2025 is the newest year that is over.
export const periods: Schemas["RewindPeriods"] = {
  kinds: [
    { kind: "all-time", from: "all", to: "all", preview: false, heard: ["all"], upcoming: null },
    {
      kind: "year",
      from: "2024",
      to: "2025",
      preview: false,
      heard: ["2025", "2024"],
      upcoming: { address: "2026", availableOn: "2026-12-25" },
    },
    {
      kind: "month",
      from: "2025-01",
      to: "2025-12",
      preview: false,
      heard: months,
      upcoming: { address: "2026-01", availableOn: "2026-02-01" },
    },
    {
      kind: "week",
      from: "2025-W01",
      to: "2026-W01",
      preview: false,
      heard: ["2026-W01", "2025-W01"],
      upcoming: { address: "2026-W02", availableOn: "2026-01-12" },
    },
  ],
};

export async function opened(page: Page, title: string) {
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
  await expect(page.locator("[data-entrance]")).toBeVisible();
}

const PICTURE = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
  "base64",
);

// openYear opens the made-up 2025 with every card as the admin, or another answer in its place.
export async function openYear(page: Page, answer = year) {
  await signIn(page);
  await page.route("**/api/rewind", (route) => route.fulfill({ json: periods }));
  await page.route("**/api/rewind/*", (route) => route.fulfill({ json: answer }));
  // On the year's last day, so its December isn't over: the longest a chart's labels get.
  await page.route("**/api/viewer", async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      response,
      json: { ...((await response.json()) as object), today: "2025-12-31" },
    });
  });
  await page.route("**/api/art/**", (route) =>
    route.fulfill({ contentType: "image/png", body: PICTURE }),
  );
  await page.goto("/rewind/2025");
  await opened(page, "2025");
  if (answer.breakdown)
    await expect(page.getByRole("option", { name: /2025 so far/ })).toBeAttached();
}
