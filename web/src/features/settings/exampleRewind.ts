import type { Schemas } from "../../api/client";

// The made-up numbers behind the examples of Rewind's cards (cardExamples.tsx): nobody's, and the same every time.

// The plays of a March, from the 1st: the cards of single days tell of the same month.
const MARCH = [
  64, 41, 22, 35, 28, 47, 71, 83, 39, 18, 0, 26, 33, 58, 92, 67, 24, 31, 45, 38, 76, 118, 85, 29,
  36, 21, 44, 69, 97, 52, 30,
].map((plays, i) => ({
  date: `2025-03-${String(i + 1).padStart(2, "0")}`,
  plays,
  durationMs: plays * 210_000,
}));

const breakdown: Schemas["RewindBreakdown"] = {
  by: "day",
  bars: MARCH.map(({ date, ...counted }) => ({ of: date, ...counted, track: null })),
};

const topDays: Schemas["RewindTopDays"] = {
  days: [...MARCH].sort((a, b) => b.plays - a.plays).slice(0, 3),
  streak: { days: 20, first: "2025-03-12", last: "2025-03-31" },
};

const clock: Schemas["RewindClock"] = {
  hours: [
    24, 11, 5, 2, 1, 3, 14, 46, 82, 71, 64, 58, 69, 75, 83, 90, 104, 133, 168, 181, 192, 164, 103,
    57,
  ],
  peak: 20,
};

const weekdays: Schemas["RewindWeekdays"] = {
  days: [212, 198, 240, 225, 301, 356, 268],
  peak: 5,
};

// EXAMPLE is a Rewind of a made-up year. Its days are those of its March.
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
    plays: 0,
    durationMs: 0,
    artists: 0,
    releases: 0,
    tracks: 0,
    daysActive: 0,
    change: null,
  },
  breakdown,
  clock,
  weekdays,
  topDays,
};
