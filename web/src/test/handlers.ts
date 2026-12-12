import { http, HttpResponse } from "msw";

import type { Schemas } from "../api/client";
import { server } from "./server";

export function problem(status: number, headers: Record<string, string> = {}, extra: object = {}) {
  return HttpResponse.json(
    { type: "about:blank", title: "t", status, requestId: `req-${String(status)}`, ...extra },
    { status, headers: { "Content-Type": "application/problem+json", ...headers } },
  );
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

export function useTotals(over: Partial<Schemas["Totals"]> = {}) {
  server.use(http.get("/api/stats/totals", () => HttpResponse.json(totals(over))));
}

export function settings(over: Partial<Schemas["Settings"]> = {}): Schemas["Settings"] {
  return {
    lbUsername: "listener",
    timezone: "Europe/Ljubljana",
    timezoneRebuild: { state: "idle", zone: null },
    guestTimeframes: ["month", "year", "all-time"],
    syncSchedule: { enabled: true, intervalHours: 6 },
    ...over,
  };
}

export function useSettings(over: Partial<Schemas["Settings"]> = {}) {
  server.use(http.get("/api/settings", () => HttpResponse.json(settings(over))));
}
