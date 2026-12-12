import createClient, { type Middleware } from "openapi-fetch";

import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Problem = Schemas["Problem"];
export type ValidationProblem = Schemas["ValidationProblem"];

// ADR-0015: every mutation carries this header (the server refuses one without it with 403, before the session).
export const CSRF_HEADER = "X-Cassetta-CSRF";
const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

const csrf: Middleware = {
  onRequest({ request }) {
    if (!SAFE_METHODS.has(request.method)) request.headers.set(CSRF_HEADER, "1");
    return request;
  },
};

// The typed client of docs/api/openapi.yaml (ADR-0004). Same origin only: the session cookie goes along, and the
// CSP's connect-src 'self' allows nothing else.
export function createApiClient() {
  const client = createClient<paths>({
    baseUrl: window.location.origin,
    credentials: "same-origin",
  });
  client.use(csrf);
  return client;
}

export type ApiClient = ReturnType<typeof createApiClient>;
