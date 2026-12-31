import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

import { viewer } from "./handlers";

// The MSW server every component test shares (src/test/setup.ts starts it). A test adds its handlers with
// server.use(); a request no handler answers fails the test. What the layout asks for at startup has an answer by default: the viewer (GET
// /api/viewer) may use everything, the setup (GET /api/setup) is done, the admin has chosen no theme (GET /api/settings/themes) and has the keyboard
// shortcuts on (GET /api/settings/keyboard-shortcuts); a test changes them with useViewer(), useSetup(), useStoredThemes() and useStoredShortcuts().
export const server = setupServer(
  http.get("/api/viewer", () => HttpResponse.json(viewer())),
  http.get("/api/setup", () =>
    HttpResponse.json({ complete: true, passwordNeeded: false, secureCookies: false }),
  ),
  http.get("/api/settings/themes", () => HttpResponse.json({ active: null, own: [] })),
  http.get("/api/settings/keyboard-shortcuts", () => HttpResponse.json({ enabled: true })),
);
