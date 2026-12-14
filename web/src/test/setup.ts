import "@testing-library/jest-dom/vitest";

import { server } from "./server";

// jsdom lays nothing out, so it has no scrollIntoView: a no-op stands in (a test that checks the call replaces it;
// the node-environment tests have no Element).
if (typeof Element !== "undefined" && !("scrollIntoView" in Element.prototype)) {
  Object.defineProperty(Element.prototype, "scrollIntoView", {
    configurable: true,
    writable: true,
    value: () => undefined,
  });
}

beforeAll(() => {
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  server.resetHandlers();
});
afterAll(() => {
  server.close();
});
