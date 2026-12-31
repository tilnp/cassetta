import { http, HttpResponse } from "msw";

import type { Schemas } from "../api/client";
import { AUTOMATIC, builtIn } from "../theme/builtin";
import { rewindCards } from "./rewindCards";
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

// sessionEnded is the 401 of a server on which the admin's session has ended: from then on it answers as to a guest.
export function sessionEnded() {
  server.use(http.get("/api/session", () => HttpResponse.json({ role: "guest" })));
  return problem(401);
}

// useSetup is the answer of GET /api/setup, by default that of an installation whose admin password is set.
export function useSetup(complete: boolean, over: Partial<Schemas["SetupStatus"]> = {}) {
  const status = { complete, passwordNeeded: false, secureCookies: false, ...over };
  server.use(http.get("/api/setup", () => HttpResponse.json(status)));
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

// rewindOffers are what the admin may open in Rewind on the viewer's day, 13 December 2026, with listens since April 2024 but
// for 2025's March, May and week 14.
export function rewindOffers(): Schemas["RewindOffer"][] {
  const months = ["2026-11", "2026-10", "2026-01", "2025-12", "2025-04", "2025-02", "2024-04"];
  const weeks = ["2026-W49", "2026-W48", "2026-W01", "2025-W13", "2025-W01", "2024-W14"];
  return [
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
      from: "2024-04",
      to: "2026-11",
      preview: false,
      heard: months,
      upcoming: { address: "2026-12", availableOn: "2027-01-01" },
    },
    {
      kind: "week",
      from: "2024-W14",
      to: "2026-W49",
      preview: false,
      heard: weeks,
      upcoming: { address: "2026-W50", availableOn: "2026-12-14" },
    },
  ];
}

// useRewindPeriods answers GET /api/rewind with those of the kinds given, all by default, each changed by over.
export function useRewindPeriods(
  kinds?: Schemas["RewindKind"][],
  over: Partial<Record<Schemas["RewindKind"], Partial<Schemas["RewindOffer"]>>> = {},
) {
  const offers = rewindOffers()
    .filter((o) => !kinds || kinds.includes(o.kind))
    .map((o) => ({ ...o, ...over[o.kind] }));
  server.use(http.get("/api/rewind", () => HttpResponse.json({ kinds: offers })));
}

// rewind is a year's answer with only the main card; over adds cards or changes it.
export function rewind(over: Partial<Schemas["Rewind"]> = {}): Schemas["Rewind"] {
  return {
    period: {
      address: "2025",
      kind: "year",
      first: "2025-01-01",
      last: "2025-12-31",
      preview: false,
      until: null,
    },
    main: {
      plays: 1234,
      durationMs: 4_000 * 60_000,
      daysActive: 210,
      artists: 87,
      releases: 120,
      tracks: 456,
      change: null,
    },
    ...over,
  };
}

// useRewind answers GET /api/rewind/{period}, whichever it is, with rewind(over).
export function useRewind(over: Partial<Schemas["Rewind"]> = {}) {
  server.use(http.get("/api/rewind/:period", () => HttpResponse.json(rewind(over))));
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
      timeframes: ["last-30-days", "last-365-days", "all-time"],
      heatmap: true,
      showMore: false,
      rewind: guestRewind(),
    },
    syncSchedule: { enabled: true, intervalHours: 6 },
    coverArt: { enabled: true },
    rewindCards: rewindCards(),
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

// useStoredThemes is a server that keeps the admin's themes and answers every request about them as Cassetta does; requests lists them.
export function useStoredThemes(start: Partial<Schemas["Themes"]> = {}) {
  const stored: Schemas["Themes"] = { active: null, own: [], ...start };
  const requests: string[] = [];
  const answer = (request: Request, change: () => void = () => undefined, status = 200) => {
    requests.push(`${request.method} ${new URL(request.url).pathname}`);
    change();
    return HttpResponse.json(stored, { status });
  };
  const index = (id: unknown) => stored.own.findIndex((t) => t.id === id);
  server.use(
    http.get("/api/settings/themes", ({ request }) => answer(request)),
    http.put("/api/settings/theme", async ({ request }) => {
      const { theme } = (await request.json()) as Schemas["ThemeChoice"];
      if (theme !== AUTOMATIC && !builtIn(theme) && index(theme) < 0)
        return problem(400, {}, { errors: [{ path: "/theme", rule: "enum" }] });
      return answer(request, () => (stored.active = theme));
    }),
    http.post("/api/settings/themes", async ({ request }) => {
      const theme = (await request.json()) as Schemas["ThemeInput"];
      const id = (stored.own.length + 1).toString(16).padStart(16, "a");
      return answer(
        request,
        () => {
          stored.own = [...stored.own, { id, ...theme }];
          stored.active = id;
        },
        201,
      );
    }),
    http.put("/api/settings/themes/:id", async ({ request, params }) => {
      const theme = (await request.json()) as Schemas["ThemeInput"];
      const id = String(params["id"]);
      if (index(id) < 0) return problem(404);
      return answer(request, () => {
        stored.own = stored.own.map((t) => (t.id === id ? { id, ...theme } : t));
        stored.active = id;
      });
    }),
    http.delete("/api/settings/themes/:id", ({ request, params }) => {
      if (index(params["id"]) < 0) return problem(404);
      return answer(request, () => {
        stored.own = stored.own.filter((t) => t.id !== params["id"]);
        if (stored.active === params["id"]) stored.active = "automatic";
      });
    }),
  );
  return { stored, requests };
}

// useStoredShortcuts is a server that keeps whether the admin's keyboard shortcuts are on; requests lists what it was asked.
export function useStoredShortcuts(enabled = true) {
  const stored: Schemas["KeyboardShortcuts"] = { enabled };
  const requests: string[] = [];
  server.use(
    http.get("/api/settings/keyboard-shortcuts", ({ request }) => {
      requests.push(request.method);
      return HttpResponse.json(stored);
    }),
    http.put("/api/settings/keyboard-shortcuts", async ({ request }) => {
      requests.push(request.method);
      stored.enabled = ((await request.json()) as Schemas["KeyboardShortcuts"]).enabled;
      return HttpResponse.json(stored);
    }),
  );
  return { stored, requests };
}
