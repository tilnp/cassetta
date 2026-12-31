import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { defineConfig } from "@playwright/test";

import { e2eBrowser } from "./browser.ts";
import { e2ePorts } from "./ports.ts";
import type { Fonts } from "./tests/fixtures.ts";

// `make e2e` builds bin/cassetta-e2e (-tags e2e, ADR-0020) first. The server gets a fresh, empty data directory per
// run, created once here (workers inherit it through the environment). It is left for the OS to clear with the rest
// of its temp directory: a few kilobytes per run.
// Playwright starts each server with this process's environment under the server's own (`{ ...process.env, ...env }`):
// the caller's Cassetta config (a CASSETTA_LOG_LEVEL_FILE exported after sourcing .env, a CASSETTA_TIMEZONE)
// must not reach them. Each inherited CASSETTA_ variable is undefined in the server's env, which Node's spawn leaves
// out. process.env itself stays as it is: test files import this config too, and the docker smoke (make docker-test)
// reads CASSETTA_DOCKER_URL.
function serverEnv(own: Record<string, string>): Record<string, string> {
  const inherited = Object.keys(process.env).filter((name) => name.startsWith("CASSETTA_"));
  const unset = Object.fromEntries(inherited.map((name) => [name, undefined]));
  return { ...unset, ...own } as Record<string, string>;
}
// The command that starts a server which ends with the runner, however that ends (#132). Playwright stops its servers only
// when it exits by itself: a SIGTERM (`timeout`, the pre-push hook) or SIGKILL leaves them running, since each has a process
// group of its own. But each server's stdin is a pipe whose other end only the runner holds, so a background reader kills
// the group when that closes. It reads a copy (file descriptor 3), because a shell gives background commands /dev/null as
// stdin. Its output goes nowhere: with the server's, Playwright would wait for it too.
function endsWithRunner(command: string): string {
  return `exec 3<&0; (read -r _ <&3; kill -KILL 0) >/dev/null 2>&1 & exec ${command} 3<&-`;
}
process.env["E2E_DATA_DIR"] ??= mkdtempSync(join(tmpdir(), "cassetta-e2e-"));
export const dataDir = process.env["E2E_DATA_DIR"];
export const emptyDataDir = `${dataDir}-empty`;
// The ports of the server, the fake ListenBrainz and the fake Cover Art Archive (`cassetta-e2e fake-lb` and `fake-caa`, an
// e2e build only; the server syncs with the one and gets covers from the other, never from the real ones): E2E_PORT,
// E2E_LB_PORT and E2E_CAA_PORT, else free ones picked once per run (workers inherit them too).
const { port, lbPort, caaPort, emptyPort } = e2ePorts(process.env);
// The browser every project runs in (E2E_BROWSER), and its preset.
const browser = e2eBrowser(process.env);
export const baseURL = `http://127.0.0.1:${port}`;
export const lbBaseURL = `http://127.0.0.1:${lbPort}`;
export const caaBaseURL = `http://127.0.0.1:${caaPort}`;
// A second server without an account, for the restore on the setup page (E2E_EMPTY_PORT, its data next to the other's).
export const emptyBaseURL = `http://127.0.0.1:${emptyPort}`;
export const lbUser = "e2e_listener"; // fake-lb's user, with 3 listens

// workerAddress is the client address this worker's requests name in X-Forwarded-For; the servers trust that from this machine, as they
// would from a reverse proxy. The sign-in limit counts attempts per client (ADR-0015), and the workers sign in at the same moment: as one
// client, some of them got a 429. A worker runs one test at a time. 198.18.0.0/15 is reserved for tests (RFC 2544).
const worker = Number(process.env["TEST_PARALLEL_INDEX"] ?? 0);
const workerAddress = `198.18.${worker >> 8}.${worker & 255}`;

// The admin's password on both servers (ADR-0015): first-run sets it with the setup code, backup with `cassetta set-password`.
export const adminPassword = "e2e admin password, test only";

// logOf is the file beside a server's data directory that has its log too: the admin reads the setup code there (ADR-0015).
export const logOf = (dir: string) => `${dir}.log`;

// app is a Cassetta server of its own at url, on the data directory dir. tee ends with it.
function app(url: string, dir: string) {
  return {
    command: endsWithRunner(
      `bash -c 'exec ../bin/cassetta-e2e serve 2> >(exec tee "$0" >&2)' '${logOf(dir)}'`,
    ),
    url: `${url}/readyz`,
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: "ignore" as const,
    stderr: "pipe" as const,
    env: serverEnv({
      CASSETTA_DATA_DIR: dir,
      CASSETTA_LISTEN_ADDR: new URL(url).host,
      CASSETTA_SECURE_COOKIES: "false",
      CASSETTA_TRUSTED_PROXIES: "127.0.0.1/32", // workerAddress
      CASSETTA_LOG_LEVEL: "warn",
      CASSETTA_E2E_LB_BASE_URL: lbBaseURL,
      CASSETTA_E2E_CAA_BASE_URL: caaBaseURL,
      // WebKit can stall on the first page with Cross-Origin-Opener-Policy (ADR-0023, until #134 is done).
      ...(browser.name === "webkit" ? { CASSETTA_E2E_NO_COOP: "true" } : {}),
    }),
  };
}

const OWN_PROJECT =
  /(first-run|import|guest-access|rewind-cards|password|admin-theme|admin-shortcuts|covers|backup)\.spec\.ts$/;

export default defineConfig<Fonts>({
  testDir: "tests",
  forbidOnly: true,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL,
    trace: "retain-on-failure",
    extraHTTPHeaders: { "X-Forwarded-For": workerAddress },
  },
  // The tests share one server and data directory, so the flows that change global state run in a fixed order:
  // first-run (sign in, setup), then import (the fake ListenBrainz's listens), then guest-access (which changes the
  // guest access and puts the default back), then rewind-cards (which switches cards of Rewind off, and on again), then password (which
  // changes it, and so ends every session, and puts it back), then admin-theme (which chooses the admin's theme, and Automatic at the end), then admin-shortcuts (which switches the admin's keyboard shortcuts off, and on at the end), then covers (which takes the fake archive down and switches covers off, and puts
  // both back), then everything else, in a project named after the browser, and beside it the tests of what fits (LAYOUT) once
  // more in a wide font (tests/fixtures.ts), and last backup (a restore replaces everything, the import that the others look at with it).
  // backup is a teardown, not a project that depends on the browser's: Playwright divides only projects that no other one depends on,
  // so --shard (CI, ADR-0023) would put every test into the first shard. As it is, the browser's two are divided and the rest runs in each.
  // But alone, backup has nothing that prepares its server: `npx playwright test covers.spec.ts backup.spec.ts`.
  projects: [
    { name: "first-run", testMatch: /first-run\.spec\.ts$/, use: { ...browser.device } },
    {
      name: "import",
      testMatch: /import\.spec\.ts$/,
      dependencies: ["first-run"],
      use: { ...browser.device },
    },
    {
      name: "guest-access",
      testMatch: /guest-access\.spec\.ts$/,
      dependencies: ["import"],
      use: { ...browser.device },
    },
    {
      name: "rewind-cards",
      testMatch: /rewind-cards\.spec\.ts$/,
      dependencies: ["guest-access"],
      use: { ...browser.device },
    },
    {
      name: "password",
      testMatch: /password\.spec\.ts$/,
      dependencies: ["rewind-cards"],
      use: { ...browser.device },
    },
    {
      name: "admin-theme",
      testMatch: /admin-theme\.spec\.ts$/,
      dependencies: ["password"],
      use: { ...browser.device },
    },
    {
      name: "admin-shortcuts",
      testMatch: /admin-shortcuts\.spec\.ts$/,
      dependencies: ["admin-theme"],
      use: { ...browser.device },
    },
    {
      name: "covers",
      testMatch: /covers\.spec\.ts$/,
      dependencies: ["admin-shortcuts"],
      teardown: "backup",
      use: { ...browser.device },
    },
    {
      name: browser.name,
      testIgnore: [OWN_PROJECT, /wide-font\.spec\.ts$/],
      dependencies: ["covers"],
      use: { ...browser.device },
    },
    {
      name: `${browser.name}-wide-font`,
      testIgnore: OWN_PROJECT,
      grep: /@layout/,
      dependencies: ["covers"],
      use: { ...browser.device, wideFont: true },
    },
    {
      name: "backup",
      testMatch: /backup\.spec\.ts$/,
      use: { ...browser.device },
    },
  ],
  webServer: [
    {
      command: endsWithRunner("../bin/cassetta-e2e fake-lb"),
      url: `${lbBaseURL}/1/user/${lbUser}/listen-count`,
      reuseExistingServer: false,
      timeout: 30_000,
      stdout: "ignore",
      stderr: "pipe",
      env: serverEnv({ CASSETTA_E2E_FAKE_LB_ADDR: `127.0.0.1:${lbPort}` }),
    },
    {
      command: endsWithRunner("../bin/cassetta-e2e fake-caa"),
      url: `${caaBaseURL}/e2e/requests`,
      reuseExistingServer: false,
      timeout: 30_000,
      stdout: "ignore",
      stderr: "pipe",
      env: serverEnv({ CASSETTA_E2E_FAKE_CAA_ADDR: `127.0.0.1:${caaPort}` }),
    },
    app(emptyBaseURL, emptyDataDir),
    app(baseURL, dataDir),
  ],
});
