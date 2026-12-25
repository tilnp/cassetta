import { defineConfig, devices } from "@playwright/test";

import base from "./playwright.config.ts";

// `make screenshots` writes docs/images with this: the e2e servers (a fresh data directory, the fake ListenBrainz) and
// only made-up listens (internal/gen/demoexport). Not a test of the app, so not part of `make e2e`.
export default defineConfig({
  ...base,
  testDir: "screenshots",
  workers: 1,
  timeout: 120_000, // the import, then the covers at two a second
  projects: [{ name: "screenshots", use: { ...devices["Desktop Chrome"] } }],
});
