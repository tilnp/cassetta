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
