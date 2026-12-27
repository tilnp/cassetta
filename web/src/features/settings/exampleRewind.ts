import type { Schemas } from "../../api/client";

// The made-up listening behind the examples of Rewind's cards (cardExamples.tsx): nobody's, and the same every time.

const ARTISTS = [
  "Copper Lanterns",
  "Mirelle Voss",
  "Northlight Choir",
  "Salt Parade",
  "Odd Weather",
  "Juno and the Tides",
  "Marrow Lane",
  "Tessellate Club",
  "Ida Fernsby",
  "Blue Ferry",
];

const ALBUMS = [
  "Paper Moons",
  "Harbour Songs",
  "Slow Machines",
  "The Long Garden",
  "Weather Report for Two",
  "Low Tide",
  "Night Bus",
  "Small Hours",
  "Glasshouse",
  "Signals",
  "Postcards",
  "Second Summer",
  "Attic Tapes",
  "Northbound",
  "A Choir of Birds",
  "Echo Park Radio",
  "Tin Roof",
  "Afterglow",
];

const TRACKS = [
  "Lighthouse",
  "Seven Stairs",
  "Golden Hour",
  "Fold the Map",
  "Carousel",
  "Half a Mile",
];

// nth is an entity by its number from 0: the names repeat where there are fewer. Without a cover it shows its initials, so nothing is requested.
const nth = (names: readonly string[], i: number) => ({
  id: i + 1,
  name: names[i % names.length] ?? "",
});
const artist = (i: number) => ({ ...nth(ARTISTS, i), cover: null });
const release = (i: number) => ({
  ...nth(ALBUMS, i),
  artist: nth(ARTISTS, i),
  compilation: false,
  cover: null,
});
const track = (i: number) => ({
  ...nth(TRACKS, i),
  artist: nth(ARTISTS, i),
  credit: [nth(ARTISTS, i)],
  cover: null,
});

const PLAY = 210_000; // ms
const top = <T>(entity: (i: number) => T, plays: number[]) =>
  plays.map((n, i) => ({ ...entity(i), rank: i + 1, plays: n, durationMs: n * PLAY }));

// The plays of a March, from the 1st: the cards of single days tell of the same month.
const MARCH = [
  64, 41, 22, 35, 28, 47, 71, 83, 39, 18, 0, 26, 33, 58, 92, 67, 24, 31, 45, 38, 76, 118, 85, 29,
  36, 21, 44, 69, 97, 52, 30,
].map((plays, i) => ({
  date: `2025-03-${String(i + 1).padStart(2, "0")}`,
  plays,
  durationMs: plays * PLAY,
}));

const sum = (plays: number[]) => plays.reduce((a, b) => a + b, 0);

const MONTHS = [
  1382,
  1204,
  sum(MARCH.map((d) => d.plays)),
  1467,
  1693,
  1318,
  982,
  1127,
  1541,
  1786,
  1904,
  1625,
];

const bar = (of: string, plays: number) => ({ of, plays, durationMs: plays * PLAY, track: null });

const byDay: Schemas["RewindBreakdown"] = {
  by: "day",
  bars: MARCH.map((d) => bar(d.date, d.plays)),
};

// BREAKDOWNS are the plays of a month, a year and all time.
export const BREAKDOWNS: readonly Schemas["RewindBreakdown"][] = [
  byDay,
  {
    by: "month",
    bars: MONTHS.map((plays, i) => ({
      ...bar(`2025-${String(i + 1).padStart(2, "0")}`, plays),
      track: track(i % TRACKS.length),
    })),
  },
  {
    by: "year",
    bars: [5210, 7874, 8406, 9038, 10_951, sum(MONTHS)].map((plays, i) =>
      bar(String(2020 + i), plays),
    ),
  },
];

// EXAMPLE is a Rewind of that year with every card. Its breakdown is the March's.
export const EXAMPLE: Schemas["Rewind"] = {
  period: {
    address: "2025",
    kind: "year",
    first: "2025-01-01",
    last: "2025-12-31",
    until: null,
    preview: false,
  },
  main: {
    plays: sum(MONTHS),
    durationMs: sum(MONTHS) * PLAY,
    artists: 412,
    releases: 698,
    tracks: 3154,
    daysActive: 351,
    change: null,
  },
  topArtists: {
    artists: top(artist, [1486, 1123, 964, 871, 702]),
    share: 0.085,
    since: "2021-10-09",
  },
  topReleases: top(release, [612, 540, 487, 455, 398]),
  topTracks: top(track, [148, 131, 126, 109, 97]),
  coverWall: ALBUMS.map((_, i) => release(i)),
  breakdown: byDay,
  clock: {
    hours: [
      24, 11, 5, 2, 1, 3, 14, 46, 82, 71, 64, 58, 69, 75, 83, 90, 104, 133, 168, 181, 192, 164, 103,
      57,
    ],
    peak: 20,
  },
  weekdays: { days: [212, 198, 240, 225, 301, 356, 268], peak: 5 },
  topDays: {
    days: [...MARCH].sort((a, b) => b.plays - a.plays).slice(0, 3),
    streak: { days: 20, first: "2025-03-12", last: "2025-03-31" },
  },
  discoveries: {
    artists: 87,
    releases: 164,
    tracks: 921,
    find: { artist: artist(5), plays: 318 },
    top: [318, 204, 151, 96, 73].map((plays, i) => ({ artist: artist(i + 5), plays })),
  },
  climbers: {
    in: [
      { artist: artist(1), now: 2, was: 9 },
      { artist: artist(2), now: 3, was: 1 },
      { artist: artist(3), now: 4, was: 0 },
    ],
    out: [{ artist: artist(8), now: 14, was: 6 }],
  },
  onRepeat: { track: track(0), week: "2025-W22", plays: 41 },
  comebacks: [
    { artist: artist(9), last: "2022-05-14", back: "2025-02-08", months: 32 },
    { artist: artist(6), last: "2023-08-30", back: "2025-06-21", months: 21 },
    { artist: artist(7), last: "2024-01-17", back: "2025-04-03", months: 14 },
  ],
  milestones: {
    plays: [{ plays: 50_000, date: "2025-06-29", track: track(1) }],
    minutes: [{ minutes: 200_000, date: "2025-11-27" }],
  },
  duo: { artists: [artist(1), artist(2)], plays: 124 },
  diversity: { top: 10, share: 0.43, playedOnce: 96 },
  artistMilestones: [
    { artist: artist(0), plays: 5000, date: "2025-10-11" },
    { artist: artist(1), plays: 2000, date: "2025-05-24" },
    { artist: artist(4), plays: 1000, date: "2025-03-08" },
  ],
  releaseMilestones: [
    { release: release(0), plays: 1000, date: "2025-11-02" },
    { release: release(1), plays: 500, date: "2025-08-16" },
    { release: release(3), plays: 250, date: "2025-02-23" },
  ],
  trackMilestones: [
    { track: track(0), plays: 200, date: "2025-12-06" },
    { track: track(1), plays: 100, date: "2025-06-14" },
    { track: track(2), plays: 50, date: "2025-01-19" },
  ],
  deepDives: [
    { release: release(3), tracks: 17 },
    { release: release(1), tracks: 14 },
    { release: release(6), tracks: 12 },
  ],
  loyal: { artists: ARTISTS.slice(0, 4).map((_, i) => artist(i)), count: 4, parts: 12 },
  binge: { artist: artist(2), date: "2025-11-15", plays: 38 },
  session: { date: "2025-03-22", plays: 103, seconds: 21_840 },
  bookends: {
    first: { at: "2025-01-01T00:24:10", track: track(4) },
    last: { at: "2025-12-31T23:41:52", track: track(2) },
  },
};
