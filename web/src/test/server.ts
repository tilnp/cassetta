import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

import { viewer } from "./handlers";

// The MSW server every component test shares (src/test/setup.ts starts it). A test adds its handlers with
// server.use(); a request no handler answers fails the test. What the layout asks for at startup has an answer by default: the viewer (GET
// /api/viewer) may use everything, and the setup (GET /api/setup) is done; a test changes them with useViewer() and useSetup().
export const server = setupServer(
  http.get("/api/viewer", () => HttpResponse.json(viewer())),
  http.get("/api/setup", () =>
    HttpResponse.json({ complete: true, passwordNeeded: false, secureCookies: false }),
  ),
);
