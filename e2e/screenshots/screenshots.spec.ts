import { readFileSync } from "node:fs";

import { expect, type Page, test } from "@playwright/test";

import { lbUser } from "../playwright.config";
import { csrf, signIn } from "../tests/helpers";

const images = "../docs/images";
const desktop = { width: 1440, height: 940 };

async function overview(page: Page): Promise<void> {
  await page.goto("/?timeframe=last-365-days");
  await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("plays");
  await expect(page.getByRole("grid", { name: /^Plays per day/ })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: /^Loading / })).toHaveCount(0);
}

test("the docs' screenshots", async ({ browser, page }) => {
  const file = process.env["E2E_DEMO_EXPORT"];
  if (!file) throw new Error("E2E_DEMO_EXPORT is not set: run make screenshots");

  await signIn(page);
  const schedule = await page.request.put("/api/settings/sync-schedule", {
    headers: csrf,
    data: { enabled: false, intervalHours: 6 },
  });
  expect(schedule.status()).toBe(200);
  await page.goto("/");
  await page.getByLabel("ListenBrainz username").fill(lbUser);
  await page.getByRole("button", { name: "Save and continue" }).click();
  await page.getByRole("link", { name: "Import an export" }).click();
  const data = page.getByRole("region", { name: "Data" });
  await data.getByLabel("ListenBrainz export (.zip)").setInputFiles({
    name: "demo.zip",
    mimeType: "application/zip",
    buffer: readFileSync(file),
  });
  await data.getByRole("button", { name: "Import" }).click();
  const report = data.getByRole("region", { name: "Import finished" });
  // The whole report: rejected listens would be named after these.
  await expect(report).toHaveText(
    "Import finishedNew listens42,000Already stored0See the overview",
    { timeout: 25_000 },
  );

  const storageState = await page.context().storageState();
  for (const colorScheme of ["dark", "light"] as const) {
    const context = await browser.newContext({
      storageState,
      colorScheme,
      viewport: desktop,
      deviceScaleFactor: 2,
      reducedMotion: "reduce",
    });
    const shot = await context.newPage();
    await overview(shot);
    await shot.screenshot({ path: `${images}/overview-${colorScheme}.png` });
    if (colorScheme === "dark") {
      await shot
        .getByRole("region", { name: "Top tracks" })
        .getByRole("button", { name: /Show more/ })
        .click();
      const dialog = shot.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      await shot.screenshot({ path: `${images}/top-tracks.png` });
      await shot.goto("/settings/guest-access");
      const card = shot.getByRole("region", { name: "Guest access" });
      await expect(card.getByRole("checkbox").first()).toBeVisible();
      await card.screenshot({ path: `${images}/guest-access.png` });
    }
    await context.close();
  }

  const phone = await browser.newContext({
    colorScheme: "dark",
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    hasTouch: true,
    isMobile: true,
    reducedMotion: "reduce",
  });
  const guest = await phone.newPage();
  await overview(guest);
  await guest.screenshot({ path: `${images}/overview-phone.png` });
  await phone.close();
});
