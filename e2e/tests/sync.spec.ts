import { expect, test } from "@playwright/test";

import { adminPassword, lbUser } from "../playwright.config";

const csrf = { "X-Cassetta-CSRF": "1" };

// ADR-0017: the admin sets up the account and starts a full sync; it fetches the fake ListenBrainz's listens, stores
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
  const setup = await request.post("/api/setup", { headers: csrf, data: { lbUsername: lbUser } });
  expect(setup.status()).toBe(201);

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
    inserted: 3,
    reconciliation: { lbCount: 3, localCount: 3, mismatch: false },
  });

  const list = await (await request.get("/api/syncs")).json();
  expect(list.syncs).toHaveLength(1);
  const ready = await (await request.get("/readyz")).json();
  expect(ready.lastSync).toMatchObject({ ok: true });
});
