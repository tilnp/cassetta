import { expect, test } from "@playwright/test";

import { adminPassword } from "../playwright.config";

const csrf = { "X-Cassetta-CSRF": "1" };

// ADR-0017: the admin starts a full sync of the account the first-run project set up; it fetches the fake ListenBrainz's listens, stores
// them and is reconciled with its listen-count. The server never reaches ListenBrainz itself (ADR-0020).
test("a manual full sync fetches the listens", async ({ request }) => {
  const login = await request.post("/api/session", {
    headers: csrf,
    data: { password: adminPassword },
  });
  expect(login.status()).toBe(200);
  // Scheduled syncs off first: one due during the test would take the job lock or add a skipped run.
  const schedule = await request.put("/api/settings/sync-schedule", {
    headers: csrf,
    data: { enabled: false, intervalHours: 6 },
  });
  expect(schedule.status()).toBe(200);
  // The first-run project has set the account up.
  expect(await (await request.get("/api/setup")).json()).toEqual({ complete: true });

  const started = await request.post("/api/syncs", { headers: csrf, data: { mode: "full" } });
  expect(started.status()).toBe(202);
  const location = started.headers()["location"];
  expect(location).toMatch(/^\/api\/syncs\/\d+$/);
  expect(await started.json()).toMatchObject({ mode: "full", status: "running" });

  let run: Record<string, unknown> = {};
  await expect
    .poll(
      async () => {
        run = await (await request.get(location ?? "")).json();
        return run["status"];
      },
      { timeout: 15_000 },
    )
    .not.toBe("running");
  expect(run).toMatchObject({
    status: "ok",
    error: null,
    fetched: 3,
    inserted: 0, // the import project stored the same listens
    reconciliation: { lbCount: 3, localCount: 3, mismatch: false },
  });

  const list = await (await request.get("/api/syncs")).json();
  expect(list.syncs).toHaveLength(1);
  const ready = await (await request.get("/readyz")).json();
  expect(ready.lastSync).toMatchObject({ ok: true });
});
