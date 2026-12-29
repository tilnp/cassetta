import { expect, test } from "@playwright/test";

import { adminPassword, dataDir, lbUser } from "../playwright.config";
import { expectAccessible, setPassword } from "./helpers";

// Runs first (the first-run project), on the fresh data directory: the admin signs in, is sent to setup, names the
// ListenBrainz account and lands on the empty overview.
test("fresh start: sign in, set up, the empty overview", async ({ page }) => {
  setPassword(dataDir);
  expect(await (await page.request.get("/api/setup")).json()).toMatchObject({
    complete: false,
  });

  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await page
    .getByRole("navigation", { name: "Settings sections" })
    .getByRole("link", { name: "Sign in" })
    .click();
  await page.getByLabel("Password").fill(adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Set up Cassetta" })).toBeVisible();
  // Settled first (a11y.spec.ts).
  await expect(page.getByLabel("Backup (.zip)")).toBeVisible();
  await expect(page.getByText("Checking for a restore…")).toBeHidden();
  await expectAccessible(page);

  // Scheduled syncs off before the account exists: one due during the tests would take the job lock.
  const schedule = await page.request.put("/api/settings/sync-schedule", {
    headers: { "X-Cassetta-CSRF": "1" },
    data: { enabled: false, intervalHours: 6 },
  });
  expect(schedule.status()).toBe(200);

  await page.getByLabel("ListenBrainz username").fill(lbUser);
  await page.getByRole("button", { name: "Save and continue" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No listens yet" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Import an export" })).toBeVisible();
  expect(await (await page.request.get("/api/setup")).json()).toMatchObject({
    complete: true,
  });
});
