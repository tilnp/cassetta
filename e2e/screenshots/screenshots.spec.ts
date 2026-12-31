import { readFileSync } from "node:fs";

import { expect, type Page, test } from "@playwright/test";

import { dataDir, lbUser } from "../playwright.config";
import { csrf, pressShortcut, runs, setPassword, shortcuts, signIn } from "../tests/helpers";

const images = "../docs/images";
const desktop = { width: 1440, height: 940 };

// storeCovers has the server get every cover the pictures show from the fake archive, whose pace is the real one's (two a
// second): a cover that isn't there within 10 seconds is a 404, asked for again.
async function storeCovers(page: Page): Promise<void> {
  for (const [chart, limit] of [
    ["artists", 5],
    ["releases", 5],
    ["tracks", 25],
  ] as const) {
    const r = await page.request.get(
      `/api/stats/top-${chart}?timeframe=last-365-days&limit=${String(limit)}`,
    );
    const top = (await r.json()) as Record<string, { cover: Cover | null }[]>;
    for (const [i, { cover }] of (top[chart] ?? []).entries()) {
      const address = i === 0 ? [cover?.small, cover?.large] : [cover?.small];
      for (const src of address)
        if (src)
          await expect
            .poll(async () => (await page.request.get(src)).status(), { timeout: 30_000 })
            .toBe(200);
    }
  }
}

// storeRewindCovers does the same for a year's Rewind: its top lists and its cover wall.
async function storeRewindCovers(page: Page, year: string): Promise<void> {
  const r = await page.request.get(`/api/rewind/${year}`);
  const { topArtists, topReleases, topTracks, coverWall } = (await r.json()) as Record<
    string,
    unknown
  >;
  const shown = JSON.stringify([topArtists, topReleases, topTracks, coverWall]);
  for (const src of new Set(shown.match(/\/api\/art\/[^"]+/g)))
    await expect
      .poll(async () => (await page.request.get(src)).status(), { timeout: 30_000 })
      .toBe(200);
}

// rewind opens a year's Rewind.
async function rewind(page: Page, year: string): Promise<void> {
  await page.goto(`/rewind/${year}`);
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("plays");
  await coversShown(page);
}

interface Cover {
  small: string;
  large: string;
}

// coversShown waits until every cover on the page is loaded.
async function coversShown(page: Page): Promise<void> {
  await expect(page.locator("main img").first()).toBeAttached();
  await expect
    .poll(() =>
      page.evaluate(() =>
        [...document.images].every(
          (i) => (i.complete && i.naturalWidth > 0) || i.getBoundingClientRect().y > innerHeight,
        ),
      ),
    )
    .toBe(true);
}

async function overview(page: Page): Promise<void> {
  await page.goto("/?timeframe=last-365-days");
  await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("plays");
  await expect(page.getByRole("grid", { name: /^Plays per day/ })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: /^Loading / })).toHaveCount(0);
  await coversShown(page);
}

// A changelog made up for the picture of About: it doesn't change with a release.
const CHANGELOG = `# Changelog

## [1.2.0] - 2030-01-02

This version is made up, for this picture. Here you read what is new in the version you run.

### Added

- **Something new,** with a sentence about what it is good for and a [link to its guide](docs/usage.md).
- **A setting for it** in Settings:
  - on, as it is at first
  - off, if you don't want it

### Changed

- **Something you know** works a little differently now, and \`this\` is how code looks.

### Fixed

- A small mistake that you may have seen on your phone.
`;

// about opens About in the made-up version.
async function about(page: Page): Promise<void> {
  await runs(page, "1.2.0", CHANGELOG);
  await page.goto("/about");
  await expect(page.getByRole("region", { name: "New in 1.2.0" })).toBeVisible();
}

test("the docs' screenshots", async ({ browser, page }) => {
  const file = process.env["E2E_DEMO_EXPORT"];
  if (!file) throw new Error("E2E_DEMO_EXPORT is not set: run make screenshots");

  setPassword(dataDir);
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

  await storeCovers(page);
  const lastYear = String(new Date().getFullYear() - 1); // over, and the made-up listens cover it
  await storeRewindCovers(page, lastYear);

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
    await rewind(shot, lastYear);
    await shot.screenshot({ path: `${images}/rewind-${colorScheme}.png` });
    if (colorScheme === "dark") {
      await overview(shot);
      await shot
        .getByRole("region", { name: "Top tracks" })
        .getByRole("button", { name: /Show more/ })
        .click();
      const dialog = shot.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      await coversShown(shot);
      await shot.screenshot({ path: `${images}/top-tracks.png` });
      await shot.goto("/settings/guest-access");
      const card = shot.getByRole("region", { name: "Guest access" });
      await expect(card.getByRole("checkbox").first()).toBeVisible();
      await card.screenshot({ path: `${images}/guest-access.png` });
      await shot.goto("/settings/appearance");
      await expect(shot.getByRole("radio", { name: "Automatic (system)" })).toBeEnabled();
      await shot
        .getByRole("region", { name: "Appearance" })
        .screenshot({ path: `${images}/themes.png` });
      await about(shot);
      await shot.screenshot({ path: `${images}/about.png` });
      await overview(shot);
      await shortcuts(shot);
      await pressShortcut(shot, "list");
      await expect(shot.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeVisible();
      await shot.getByRole("button", { name: "Close" }).blur(); // no ring around it in the picture
      await shot.screenshot({ path: `${images}/shortcuts.png` });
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
  await about(guest);
  await guest.screenshot({ path: `${images}/about-phone.png` });
  await guest.getByRole("button", { name: "Keyboard shortcuts" }).tap();
  await expect(guest.getByRole("dialog", { name: "Keyboard shortcuts" })).toBeVisible();
  await guest.screenshot({ path: `${images}/shortcuts-phone.png` });
  await phone.close();
});
