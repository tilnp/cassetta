import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

import { viewer } from "./handlers";

// The MSW server every component test shares (src/test/setup.ts starts it). A test adds its handlers with
// server.use(); a request no handler answers fails the test. The viewer (GET /api/viewer), which the layout asks for
// at startup, answers everything by default; a test narrows it with useViewer().
export const server = setupServer(http.get("/api/viewer", () => HttpResponse.json(viewer())));
