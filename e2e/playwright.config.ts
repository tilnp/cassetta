import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { defineConfig, devices } from "@playwright/test";

// `make e2e` builds bin/cassetta-e2e (-tags e2e, ADR-0020) first. The server gets a fresh, empty data directory per
// run, created once here (workers inherit it through the environment). It is left for the OS to clear with the rest
// of its temp directory: a few kilobytes per run.
process.env["E2E_DATA_DIR"] ??= mkdtempSync(join(tmpdir(), "cassetta-e2e-"));
const dataDir = process.env["E2E_DATA_DIR"];
const port = process.env["E2E_PORT"] ?? "18080";
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "tests",
  forbidOnly: true,
  retries: 0,
  reporter: [["list"]],
  use: { baseURL, trace: "retain-on-failure" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
  webServer: {
    command: "../bin/cassetta-e2e serve",
    url: `${baseURL}/readyz`,
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: "ignore",
    stderr: "pipe",
    env: {
      CASSETTA_DATA_DIR: dataDir,
      CASSETTA_LISTEN_ADDR: `127.0.0.1:${port}`,
      CASSETTA_SECURE_COOKIES: "false",
      CASSETTA_LOG_LEVEL: "warn",
    },
  },
});
