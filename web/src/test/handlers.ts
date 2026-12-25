import { http, HttpResponse } from "msw";

import type { Schemas } from "../api/client";
import { server } from "./server";

export function problem(status: number, headers: Record<string, string> = {}, extra: object = {}) {
  return HttpResponse.json(
    { type: "about:blank", title: "t", status, requestId: `req-${String(status)}`, ...extra },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
}

// conflict is a 409 of a problem type of its own (docs/api/problems.md).
export function conflict(type: string) {
  return problem(409, {}, { type: problemURI(type) });
}

export function problemURI(type: string) {
  return `https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#${type}`;
}

export function useSession(role: Schemas["Session"]["role"]) {
  server.use(http.get("/api/session", () => HttpResponse.json({ role })));
}

export function useSetup(complete: boolean) {
  server.use(http.get("/api/setup", () => HttpResponse.json({ complete })));
}

export function totals(over: Partial<Schemas["Totals"]> = {}): Schemas["Totals"] {
  return {
    timeframe: { kind: "all-time", first: null, last: null },
    plays: 0,
    durationMs: 0,
    artists: 0,
    releases: 0,
    tracks: 0,
    ...over,
  };
}

// guestRewind is what guests may see of Rewind on a new installation (ADR-0034).
export function guestRewind(over: Partial<Schemas["GuestRewind"]> = {}): Schemas["GuestRewind"] {
  return {
    year: { enabled: true, unlimited: false, lookback: 5 },
    month: { enabled: true, unlimited: false, lookback: 12 },
    week: { enabled: false, unlimited: false, lookback: 4 },
    allTime: false,
    singleDays: false,
    listeningHabits: false,
    ...over,
  };
}

export function viewer(over: Partial<Schemas["Viewer"]> = {}): Schemas["Viewer"] {
  return {
    timeframes: [
      "last-24-hours",
      "last-7-days",
      "last-30-days",
      "last-365-days",
      "day",
      "week",
      "month",
      "year",
      "custom",
      "all-time",
    ],
    heatmap: true,
    customRangeWholeMonths: false,
    topListLimit: 500,
    rewind: [
      { kind: "all-time", from: null },
      { kind: "year", from: null },
      { kind: "month", from: null },
      { kind: "week", from: null },
    ],
    today: "2026-12-13",
    ...over,
  };
}

export function useViewer(over: Partial<Schemas["Viewer"]> = {}) {
  server.use(http.get("/api/viewer", () => HttpResponse.json(viewer(over))));
}

export function useTotals(over: Partial<Schemas["Totals"]> = {}) {
  server.use(http.get("/api/stats/totals", () => HttpResponse.json(totals(over))));
}

export function streaks(over: Partial<Schemas["Streaks"]> = {}): Schemas["Streaks"] {
  return {
    timeframe: { kind: "all-time", first: null, last: null },
    longest: { days: 12, first: "2025-03-03", last: "2025-03-14" },
    current: { days: 3, first: "2026-12-11", last: "2026-12-13" },
    activeDays: 1204,
    averageDailyPlays: 37.2849,
    ...over,
  };
}

export function useStreaks(over: Partial<Schemas["Streaks"]> = {}) {
  server.use(http.get("/api/stats/streaks", () => HttpResponse.json(streaks(over))));
}

export function useHeatmap(days: Schemas["Heatmap"]["days"] = []) {
  server.use(
    http.get("/api/stats/heatmap", () =>
      HttpResponse.json({ timeframe: { kind: "all-time", first: null, last: null }, days }),
    ),
  );
}

// useCharts answers the three top lists with n entries each ("Artist 1", "Album 1", "Track 1"…), paged.
export function useCharts(n = 3) {
  const page = (request: Request) => {
    const q = new URL(request.url).searchParams;
    const offset = Number(q.get("offset") ?? 0);
    const limit = Number(q.get("limit") ?? 50);
    const ranks = Array.from(
      { length: Math.max(0, Math.min(limit, n - offset)) },
      (_, i) => offset + i + 1,
    );
    const timeframe = { kind: q.get("timeframe") ?? "all-time", first: null, last: null };
    return { timeframe, total: n, ranks };
  };
  const entry = (name: string, rank: number) => ({
    rank,
    id: rank,
    name: `${name} ${String(rank)}`,
    plays: 100 - rank,
    durationMs: 0,
    cover: null,
  });
  const artist = { id: 1, name: "Artist 1" };
  server.use(
    http.get("/api/stats/top-artists", ({ request }) => {
      const { timeframe, total, ranks } = page(request);
      return HttpResponse.json({ timeframe, total, artists: ranks.map((r) => entry("Artist", r)) });
    }),
    http.get("/api/stats/top-releases", ({ request }) => {
      const { timeframe, total, ranks } = page(request);
      return HttpResponse.json({
        timeframe,
        total,
        releases: ranks.map((r) => ({ ...entry("Album", r), artist, compilation: false })),
      });
    }),
    http.get("/api/stats/top-tracks", ({ request }) => {
      const { timeframe, total, ranks } = page(request);
      return HttpResponse.json({
        timeframe,
        total,
        tracks: ranks.map((r) => ({ ...entry("Track", r), artist, credit: [artist] })),
      });
    }),
  );
}

export function settings(over: Partial<Schemas["Settings"]> = {}): Schemas["Settings"] {
  return {
    lbUsername: "listener",
    timezone: "Europe/Ljubljana",
    timezoneRebuild: { state: "idle", zone: null },
    guestAccess: {
      timeframes: ["last-30-days", "last-365-days", "month", "year", "all-time"],
      heatmap: true,
      showMore: false,
      rewind: guestRewind(),
    },
    syncSchedule: { enabled: true, intervalHours: 6 },
    coverArt: { enabled: true },
    ...over,
  };
}

export function useSettings(over: Partial<Schemas["Settings"]> = {}) {
  server.use(http.get("/api/settings", () => HttpResponse.json(settings(over))));
}

const noRejections: Schemas["Rejections"] = {
  malformed: 0,
  missingMsid: 0,
  fractionalListenedAt: 0,
  invalidListenedAt: 0,
  blankArtistName: 0,
  blankTrackName: 0,
};

export function syncRun(over: Partial<Schemas["SyncRun"]> = {}): Schemas["SyncRun"] {
  return {
    id: 1,
    mode: "incremental",
    status: "ok",
    startedAt: "2026-12-12T10:00:00Z",
    finishedAt: "2026-12-12T10:00:05Z",
    fetched: 120,
    inserted: 100,
    updated: 3,
    vanished: 0,
    rejected: noRejections,
    error: null,
    reconciliation: null,
    ...over,
  };
}

export function useSyncs(...runs: Schemas["SyncRun"][]) {
  server.use(http.get("/api/syncs", () => HttpResponse.json({ syncs: runs })));
}

export function importJob(over: Partial<Schemas["ImportJob"]> = {}): Schemas["ImportJob"] {
  return {
    id: 7,
    status: "queued",
    bytes: 1234,
    total: null,
    listens: 0,
    inserted: 0,
    duplicates: 0,
    rejected: noRejections,
    error: null,
    createdAt: "2026-12-12T10:00:00Z",
    finishedAt: null,
    ...over,
  };
}

export function restore(over: Partial<Schemas["Restore"]> = {}): Schemas["Restore"] {
  return {
    status: "running",
    total: 400,
    listens: 0,
    backupTime: "2026-12-20T08:00:00Z",
    startedAt: "2026-12-24T10:00:00Z",
    finishedAt: null,
    error: null,
    ...over,
  };
}

export const noRestore = restore({
  status: "none",
  total: 0,
  backupTime: null,
  startedAt: null,
});

export function useRestore(over: Schemas["Restore"] = noRestore) {
  server.use(http.get("/api/restore", () => HttpResponse.json(over)));
}
