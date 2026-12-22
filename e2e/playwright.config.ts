import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { defineConfig, devices } from "@playwright/test";

import { e2ePorts } from "./ports.ts";

// `make e2e` builds bin/cassetta-e2e (-tags e2e, ADR-0020) first. The server gets a fresh, empty data directory per
// run, created once here (workers inherit it through the environment). It is left for the OS to clear with the rest
// of its temp directory: a few kilobytes per run.
// Playwright starts the servers with this process's environment under their own: the caller's Cassetta config (a
// CASSETTA_ADMIN_PASSWORD_HASH_FILE exported after sourcing .env, a CASSETTA_TIMEZONE) must not reach them.
for (const name of Object.keys(process.env)) {
  if (name.startsWith("CASSETTA_")) delete process.env[name];
}
process.env["E2E_DATA_DIR"] ??= mkdtempSync(join(tmpdir(), "cassetta-e2e-"));
const dataDir = process.env["E2E_DATA_DIR"];
// The server's and the fake ListenBrainz's (`cassetta-e2e fake-lb`, an e2e build only; the server syncs with it,
// never with LB) ports: E2E_PORT and E2E_LB_PORT, else free ones picked once per run (workers inherit them too).
const { port, lbPort } = e2ePorts(process.env);
const baseURL = `http://127.0.0.1:${port}`;
const lbBaseURL = `http://127.0.0.1:${lbPort}`;
export const lbUser = "e2e_listener"; // fake-lb's user, with 3 listens

// Test-only admin credentials (ADR-0015): the hash (cheapest accepted argon2id parameters) of this password.
export const adminPassword = "e2e admin password, test only";
const adminPasswordHash =
  "$argon2id$v=19$m=19456,t=1,p=1$Y2Fzc2V0dGEtZTJlLXNhbHQ$+/4HKQGVsHjMdC0C36BrUxoVA2gTrgRtblr5boA66yE";

export default defineConfig({
  testDir: "tests",
  forbidOnly: true,
  retries: 0,
  reporter: [["list"]],
  use: { baseURL, trace: "retain-on-failure" },
  // The tests share one server and data directory, so the flows that change global state run in a fixed order:
  // first-run (sign in, setup), then import (the fake ListenBrainz's listens), then guest-access (which changes the
  // guest access and puts the default back), then everything else.
  projects: [
    { name: "first-run", testMatch: /first-run\.spec\.ts$/, use: { ...devices["Desktop Chrome"] } },
    {
      name: "import",
      testMatch: /import\.spec\.ts$/,
      dependencies: ["first-run"],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "guest-access",
      testMatch: /guest-access\.spec\.ts$/,
      dependencies: ["import"],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "chromium",
      testIgnore: /(first-run|import|guest-access)\.spec\.ts$/,
      dependencies: ["guest-access"],
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: [
    {
      command: "../bin/cassetta-e2e fake-lb",
      url: `${lbBaseURL}/1/user/${lbUser}/listen-count`,
      reuseExistingServer: false,
      timeout: 30_000,
      stdout: "ignore",
      stderr: "pipe",
      env: { CASSETTA_E2E_FAKE_LB_ADDR: `127.0.0.1:${lbPort}` },
    },
    {
      command: "../bin/cassetta-e2e serve",
      url: `${baseURL}/readyz`,
      reuseExistingServer: false,
      timeout: 30_000,
      stdout: "ignore",
      stderr: "pipe",
      env: {
        CASSETTA_ADMIN_PASSWORD_HASH: adminPasswordHash,
        CASSETTA_DATA_DIR: dataDir,
        CASSETTA_LISTEN_ADDR: `127.0.0.1:${port}`,
        CASSETTA_SECURE_COOKIES: "false",
        CASSETTA_LOG_LEVEL: "warn",
        CASSETTA_E2E_LB_BASE_URL: lbBaseURL,
      },
    },
  ],
});
