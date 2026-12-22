import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { test } from "node:test";

// The e2e servers must not inherit the caller's Cassetta config: a CASSETTA_ADMIN_PASSWORD_HASH_FILE exported in the
// shell (after sourcing .env) made `serve` refuse its config, and CASSETTA_TIMEZONE changed the zone the tests assert
// against. Playwright starts each web server with `{ ...process.env, ...env }` (Node's spawn skips undefined values),
// so the config is loaded in a child process with both set and that merge is checked. Loading the config must not
// change the loading process's own environment: the docker smoke (make docker-test) imports it for its constants and
// reads CASSETTA_DOCKER_URL.
test("the e2e servers get only the config's own CASSETTA_ variables", () => {
  const script = `
    const { default: config } = await import("./playwright.config.ts");
    const servers = config.webServer.map((s) => {
      const merged = { ...process.env, ...s.env };
      const inherited = Object.keys(merged).filter((k) => k.startsWith("CASSETTA_") && merged[k] !== undefined);
      const own = Object.keys(s.env).filter((k) => k.startsWith("CASSETTA_") && s.env[k] !== undefined);
      return { inherited: inherited.sort(), own: own.sort() };
    });
    console.log(JSON.stringify({ servers, dockerURL: process.env.CASSETTA_DOCKER_URL ?? null }));
  `;
  const out = execFileSync(process.execPath, ["--input-type=module", "-e", script], {
    cwd: import.meta.dirname,
    encoding: "utf8",
    env: {
      ...process.env,
      CASSETTA_ADMIN_PASSWORD_HASH_FILE: "/nonexistent/hash",
      CASSETTA_TIMEZONE: "Pacific/Kiritimati",
      CASSETTA_DOCKER_URL: "http://127.0.0.1:1",
      E2E_DATA_DIR: "/nonexistent/data", // no temp directory, no picked ports
      E2E_PORT: "18090",
      E2E_LB_PORT: "18091",
    },
  });
  const { servers, dockerURL } = JSON.parse(out) as {
    servers: { inherited: string[]; own: string[] }[];
    dockerURL: string | null;
  };
  assert.equal(
    dockerURL,
    "http://127.0.0.1:1",
    "loading the config changed the process's environment",
  );
  assert.equal(servers.length, 2);
  for (const { inherited, own } of servers) {
    assert.ok(own.length > 0);
    assert.deepEqual(inherited, own);
  }
});
