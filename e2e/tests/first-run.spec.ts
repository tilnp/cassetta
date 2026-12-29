import { expect, type Page, test } from "@playwright/test";

import { adminPassword, dataDir, lbUser } from "../playwright.config";
import { expectAccessible, setupCode } from "./helpers";

const setupPage = (page: Page) => page.getByRole("heading", { level: 1, name: "Set up Cassetta" });

// Runs first (the first-run project), on the fresh data directory: the admin sets the password with the code from the log and closes the
// browser. Another one goes on with the sign-in, never asks for a code, names the ListenBrainz account and lands on the empty overview.
test("fresh start: the code, the password, the sign-in, the account, the empty overview", async ({
  page,
  browser,
}) => {
  expect(await (await page.request.get("/api/setup")).json()).toMatchObject({
    complete: false,
    passwordNeeded: true,
  });

  const first = await browser.newContext();
  const interrupted = await first.newPage();
  await interrupted.goto("/rewind"); // every address leads to the setup
  await expect(setupPage(interrupted)).toBeVisible();
  const code = interrupted.getByLabel("Setup code");
  await code.fill("0000-0000-0000-0000-0000-0000");
  await expectAccessible(interrupted);
  await interrupted.getByLabel("New password").fill(adminPassword);
  await interrupted.getByLabel("Repeat the password").fill(adminPassword);
  await interrupted.keyboard.press("Enter");
  await expect(code).toHaveAccessibleDescription(/^Wrong code\./);
  await expect(code).toBeFocused();
  await expectAccessible(interrupted);
  await code.fill(setupCode(dataDir));
  await interrupted.getByRole("button", { name: "Set the password" }).click();
  await expect(interrupted.getByLabel("ListenBrainz username")).toBeFocused();
  await first.close();

  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.getByLabel("Password").fill(adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(setupPage(page)).toBeVisible();
  await expect(page.getByLabel("Setup code")).toHaveCount(0);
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
    passwordNeeded: false,
  });
});
