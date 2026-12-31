import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { test } from "node:test";

// The e2e servers must not inherit the caller's Cassetta config: a CASSETTA_LOG_LEVEL_FILE exported in the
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
      CASSETTA_LOG_LEVEL_FILE: "/nonexistent/level",
      CASSETTA_TIMEZONE: "Pacific/Kiritimati",
      CASSETTA_DOCKER_URL: "http://127.0.0.1:1",
      E2E_DATA_DIR: "/nonexistent/data", // no temp directory, no picked ports
      E2E_PORT: "18090",
      E2E_LB_PORT: "18091",
      E2E_CAA_PORT: "18092",
      E2E_EMPTY_PORT: "18093",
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
  assert.equal(servers.length, 4);
  // No test may reach the real services: both servers are pointed at both fakes.
  for (const name of ["CASSETTA_E2E_LB_BASE_URL", "CASSETTA_E2E_CAA_BASE_URL"])
    for (const app of servers.slice(2)) assert.ok(app.own.includes(name), name);
  for (const { inherited, own } of servers) {
    assert.ok(own.length > 0);
    assert.deepEqual(inherited, own);
  }
});

interface Project {
  name: string;
  browser: string;
  wideFont: boolean;
}

// projectBrowsers loads the config with E2E_BROWSER set (undefined: unset) and gives each project's name, browser and font.
function projectBrowsers(browser: string | undefined): Project[] {
  const script = `
    const { default: config } = await import("./playwright.config.ts");
    console.log(JSON.stringify(config.projects.map((p) => ({
      name: p.name,
      browser: p.use?.browserName ?? p.use?.defaultBrowserType,
      wideFont: p.use?.wideFont ?? false,
    }))));
  `;
  const env: NodeJS.ProcessEnv = {
    ...process.env,
    E2E_DATA_DIR: "/nonexistent/data",
    E2E_PORT: "18090",
    E2E_LB_PORT: "18091",
    E2E_CAA_PORT: "18092",
    E2E_EMPTY_PORT: "18093",
  };
  delete env["E2E_BROWSER"];
  if (browser !== undefined) env["E2E_BROWSER"] = browser;
  const out = execFileSync(process.execPath, ["--input-type=module", "-e", script], {
    cwd: import.meta.dirname,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
    env,
  });
  return JSON.parse(out) as Project[];
}

test("E2E_BROWSER picks the browser of every project, Chromium by default", () => {
  for (const [value, want] of [
    [undefined, "chromium"],
    ["", "chromium"],
    ["chromium", "chromium"],
    ["firefox", "firefox"],
    ["webkit", "webkit"],
  ] as const) {
    assert.deepEqual(
      projectBrowsers(value),
      [
        "first-run",
        "import",
        "guest-access",
        "rewind-cards",
        "password",
        "admin-theme",
        "admin-shortcuts",
        "covers",
        want,
        `${want}-wide-font`,
        "backup",
      ].map((name) => ({
        name,
        browser: want,
        wideFont: name.endsWith("-wide-font"),
      })),
      `E2E_BROWSER=${String(value)}`,
    );
  }
});

// A typo must not run the suite in another browser than the one asked for.
test("an unknown E2E_BROWSER fails and names the allowed ones", () => {
  for (const value of ["safari", "Firefox", "firefox ", "constructor"]) {
    assert.throws(
      () => projectBrowsers(value),
      (err: { stderr?: string }) => {
        assert.match(err.stderr ?? "", /E2E_BROWSER .*chromium, firefox or webkit/);
        return true;
      },
      value,
    );
  }
});

// ADR-0023: WebKit can stall on a page with Cross-Origin-Opener-Policy (until #134 is done), so only its run leaves the header out.
test("only the WebKit run switches Cross-Origin-Opener-Policy off", () => {
  const script = `
    const { default: config } = await import("./playwright.config.ts");
    console.log(JSON.stringify(config.webServer.map((s) => s.env.CASSETTA_E2E_NO_COOP ?? null)));
  `;
  for (const [browser, want] of [
    ["", null],
    ["chromium", null],
    ["firefox", null],
    ["webkit", "true"],
  ] as const) {
    const out = execFileSync(process.execPath, ["--input-type=module", "-e", script], {
      cwd: import.meta.dirname,
      encoding: "utf8",
      env: {
        ...process.env,
        CASSETTA_E2E_NO_COOP: "true", // the caller's own is not passed on
        E2E_BROWSER: browser,
        E2E_DATA_DIR: "/nonexistent/data",
        E2E_PORT: "18090",
        E2E_LB_PORT: "18091",
        E2E_CAA_PORT: "18092",
        E2E_EMPTY_PORT: "18093",
      },
    });
    assert.deepEqual(JSON.parse(out), [null, null, want, want], `E2E_BROWSER=${browser}`);
  }
});

// The sign-in limit counts attempts per client (ADR-0015), and the workers sign in at the same moment: all from one address, some got
// a 429. So each worker is a client of its own, by the setting that every installation behind a proxy uses.
test("each worker signs in from an address of its own", () => {
  const script = `
    const { default: config } = await import("./playwright.config.ts");
    console.log(JSON.stringify({
      client: config.use.extraHTTPHeaders["X-Forwarded-For"],
      trusted: config.webServer.map((s) => s.env.CASSETTA_TRUSTED_PROXIES ?? null),
    }));
  `;
  const clients = [undefined, "0", "1", "255", "256"].map((worker) => {
    const env: NodeJS.ProcessEnv = {
      ...process.env,
      CASSETTA_TRUSTED_PROXIES: "0.0.0.0/0", // the caller's own is not passed on
      E2E_DATA_DIR: "/nonexistent/data",
      E2E_PORT: "18090",
      E2E_LB_PORT: "18091",
      E2E_CAA_PORT: "18092",
      E2E_EMPTY_PORT: "18093",
    };
    delete env["TEST_PARALLEL_INDEX"];
    if (worker !== undefined) env["TEST_PARALLEL_INDEX"] = worker;
    const out = execFileSync(process.execPath, ["--input-type=module", "-e", script], {
      cwd: import.meta.dirname,
      encoding: "utf8",
      env,
    });
    const { client, trusted } = JSON.parse(out) as { client: string; trusted: (string | null)[] };
    assert.deepEqual(trusted, [null, null, "127.0.0.1/32", "127.0.0.1/32"]);
    return client;
  });
  assert.deepEqual(clients, [
    "198.18.0.0",
    "198.18.0.0",
    "198.18.0.1",
    "198.18.0.255",
    "198.18.1.0",
  ]);
});

// listTests lists the tests that a run in the browser would have: "[chromium] › home.spec.ts:56:3 › the custom range …".
// args are options, or the files of tests to run.
function listTests(browser: string, ...args: string[]): string[] {
  const out = execFileSync("npx", ["playwright", "test", "--list", ...args], {
    cwd: import.meta.dirname,
    encoding: "utf8",
    env: {
      ...process.env,
      E2E_BROWSER: browser,
      E2E_DATA_DIR: "/nonexistent/data",
      E2E_PORT: "18090",
      E2E_LB_PORT: "18091",
      E2E_CAA_PORT: "18092",
      E2E_EMPTY_PORT: "18093",
    },
  });
  return out
    .split("\n")
    .filter((line) => line.startsWith("  ["))
    .map((line) => line.trim());
}

// ADR-0023: CI runs a browser's tests in shards. Playwright never divides the projects that another one depends on: when `backup`
// depended on all the others, shard 1 ran everything and shard 2 nothing, without a word.
test("the shards of a browser run every test, each its own part", () => {
  const shared =
    /^\[(first-run|import|guest-access|rewind-cards|password|admin-theme|admin-shortcuts|covers|backup)\]/;
  const whole = listTests("webkit");
  const own = whole.filter((line) => !shared.test(line));
  assert.ok(own.length > 500, `${own.length} tests in the browser's projects`);
  for (const total of [2, 3]) {
    const shards = Array.from({ length: total }, (_, i) =>
      listTests("webkit", `--shard=${i + 1}/${total}`),
    );
    for (const [i, shard] of shards.entries()) {
      const name = `shard ${i + 1}/${total}`;
      // What prepares the server, and the backup after it, run in full in each.
      assert.deepEqual(
        shard.filter((line) => shared.test(line)),
        whole.filter((line) => shared.test(line)),
        name,
      );
      const part = shard.filter((line) => !shared.test(line)).length;
      assert.ok(part > own.length / total / 2, `${name} has only ${part} of ${own.length} tests`);
    }
    assert.deepEqual(
      shards
        .flat()
        .filter((line) => !shared.test(line))
        .sort(),
      [...own].sort(),
      `${total} shards: every test once`,
    );
  }
});

// A restore replaces everything the other tests look at (ADR-0019), so `backup` runs after all of them: Playwright runs a
// teardown when its project and all that depend on that one, directly or not, have finished.
test("backup is the last project", () => {
  const script = `
    const { default: config } = await import("./playwright.config.ts");
    console.log(JSON.stringify(config.projects.map(({ name, dependencies, teardown }) => ({ name, dependencies, teardown }))));
  `;
  const out = execFileSync(process.execPath, ["--input-type=module", "-e", script], {
    cwd: import.meta.dirname,
    encoding: "utf8",
    env: { ...process.env, E2E_BROWSER: "webkit", E2E_DATA_DIR: "/nonexistent/data" },
  });
  const projects = JSON.parse(out) as {
    name: string;
    dependencies?: string[];
    teardown?: string;
  }[];
  const [setup, ...others] = projects.filter((p) => p.teardown === "backup");
  assert.ok(setup, "no project has backup as its teardown");
  assert.deepEqual(others, []);
  const byName = new Map(projects.map((p) => [p.name, p]));
  const waitsFor = (name: string, on: string): boolean =>
    (byName.get(name)?.dependencies ?? []).some((d) => d === on || waitsFor(d, on));
  for (const { name } of projects) {
    if (name === "backup" || name === setup.name) continue;
    assert.ok(
      waitsFor(name, setup.name) || waitsFor(setup.name, name),
      `backup doesn't wait for ${name}`,
    );
  }
});

// Playwright adds a teardown to the project it belongs to, but not the other way round (docs/testing.md, "Running one test").
test("the backup tests run by themselves with the covers' named too", () => {
  const list = listTests("chromium", "covers.spec.ts", "backup.spec.ts");
  for (const project of ["first-run", "import", "covers", "backup"])
    assert.ok(
      list.some((line) => line.startsWith(`[${project}] › `)),
      project,
    );
  assert.ok(!list.some((line) => line.startsWith("[chromium")));
});

// ADR-0023 (A wide font): a second run is worth its time only for a test whose outcome the text's width can change.
test("the wide-font run has the tests of what fits, not of fixed sizes or behaviour", () => {
  const list = listTests("chromium");
  // "home.spec.ts › the custom range …", without the line.
  const testsOf = (project: string) =>
    list
      .filter((line) => line.startsWith(`[${project}] › `))
      .map((line) => line.replace(/^.*?\] › /, "").replace(/:\d+:\d+/, ""));
  const all = testsOf("chromium");
  const wide = testsOf("chromium-wide-font");
  const some = (tests: string[], part: string) => tests.some((t) => t.includes(part));

  for (const part of [
    "home.spec.ts › the overview's largest numbers fit",
    "home.spec.ts › the top 25's largest numbers fit",
    "› the overview's skeleton has the loaded layout",
    "› the overview fits 1920 × 930",
    "› a tap shows it inside the window",
    "rewind.spec.ts › the largest numbers fit",
    "› the text fits the window",
    "settings-index.spec.ts › a short page doesn't scroll",
    "shortcuts.spec.ts › the list's text fits every window",
    "skeleton.spec.ts",
    "wide-font.spec.ts",
  ])
    assert.ok(some(wide, part), `not in the wide font: ${part}`);

  // These still run, in the machine's font.
  for (const part of [
    "cut.spec.ts",
    "layout.spec.ts",
    "› the lead art is a square",
    "› its columns follow the screen",
    "› the top 25's separators",
    "› the top 25's rows",
    "› in a short window the top 25 keeps 21 rem columns",
    "› the stats' skeleton has the loaded layout with wide letters",
    "› on hover it floats above its day",
    "› says what a day opens",
  ]) {
    assert.ok(some(all, part), `runs nowhere: ${part}`);
    assert.ok(!some(wide, part), `needs no wide font: ${part}`);
  }

  // Nothing runs in the wide font only, but the check of that font.
  assert.deepEqual(
    wide.filter((t) => !all.includes(t) && !t.startsWith("wide-font.spec.ts")),
    [],
  );
});
