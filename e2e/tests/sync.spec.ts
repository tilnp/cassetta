import { expect, test } from "@playwright/test";

import { lbBaseURL } from "../playwright.config";
import { signIn } from "./helpers";

// ADR-0017: the admin starts a full sync from the settings page; it fetches the fake ListenBrainz's listens and is
// reconciled with its listen-count. The import project stored the same listens, so nothing is new. The server never
// reaches ListenBrainz itself (ADR-0020).
test("a full sync from the settings page fetches the listens", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings/sync");
  const card = page.getByRole("region", { name: "Sync with ListenBrainz" });
  await expect(card.getByText("No syncs yet.")).toBeVisible();

  await card.getByRole("button", { name: "Full sync" }).click();

  const run = card.getByRole("list", { name: "Latest syncs" }).getByRole("listitem").first();
  await expect(run).toContainText("OK", { timeout: 15_000 });
  await expect(run).toContainText("Full");
  await expect(card.getByText("Sync started.")).toHaveCount(0); // it said so only while the sync ran
  await expect(run).toContainText("3 fetched · 0 new · 0 updated · 0 removed");
  await expect(run).not.toContainText("check the account");

  const list = await (await page.request.get("/api/syncs")).json();
  expect(list.syncs).toHaveLength(1);
  expect(list.syncs[0]).toMatchObject({
    mode: "full",
    status: "ok",
    error: null,
    fetched: 3,
    inserted: 0,
    reconciliation: { lbCount: 3, localCount: 3, mismatch: false, lbBehind: 0 },
  });
});

// ADR-0017, amendment of 2026-12-30: ListenBrainz answers with an HTML page instead of JSON now and then. The sync asks again,
// after 2 s, and ends well. After the full sync above, whose run is the only one until then.
test("an HTML page from ListenBrainz doesn't fail a sync", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings/sync");
  const card = page.getByRole("region", { name: "Sync with ListenBrainz" });
  const runs = card.getByRole("list", { name: "Latest syncs" }).getByRole("listitem");
  await expect(runs).toHaveCount(1);
  expect((await fetch(`${lbBaseURL}/e2e/html`, { method: "PUT" })).status).toBe(200);

  await card.getByRole("button", { name: "Sync new listens" }).click();

  await expect(runs).toHaveCount(2);
  await expect(runs.first()).toContainText("Incremental");
  await expect(runs.first()).toContainText("OK", { timeout: 15_000 });
  await expect(runs.first()).toContainText("3 fetched · 0 new · 0 updated · 0 removed");
  expect(await (await fetch(`${lbBaseURL}/e2e/queued`)).text()).toBe("0"); // the page was sent
});
