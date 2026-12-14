import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

import { csrf, signIn } from "./helpers";

// Runs in its own project after the import (3 listens of "E2E Artist" on 2023-11-14) and before the shared tests: it
// changes the guest access and puts the default back. The guest sees only what the admin allows, and the server
// refuses the rest (ADR-0012, ADR-0014). Hiding an entity needs M11's edits; until then the Go API test of admin and
// guest counts with a hidden artist (internal/api TestStatsThroughTheAPI) covers it.

async function setGuestAccess(
  request: APIRequestContext,
  timeframes: string[],
  heatmap: boolean,
  showMore = false,
) {
  const r = await request.put("/api/settings/guest-access", {
    headers: csrf,
    data: { timeframes, heatmap, showMore },
  });
  expect(r.status()).toBe(200);
}

function picker(page: Page) {
  return page.getByRole("navigation", { name: "Timeframe" });
}

test.describe.configure({ mode: "serial" });

test.afterAll(async ({ browser }) => {
  const page = await browser.newPage();
  await signIn(page);
  // the defaults (ADR-0014 amendment 2026-12-14)
  await setGuestAccess(
    page.request,
    ["last-30-days", "last-365-days", "month", "year", "all-time"],
    true,
  );
  await page.close();
});

test("a guest sees only the allowed periods, no heatmap and no streak dates", async ({
  browser,
  page,
}) => {
  const admin = await browser.newPage();
  await signIn(admin);
  await setGuestAccess(admin.request, ["last-365-days", "year", "all-time"], false);

  await page.goto("/?timeframe=all-time");
  await expect(picker(page).getByRole("link")).toHaveText(["Year", "All"]);
  const stats = page.getByRole("region", { name: "All time" });
  await expect(stats).toContainText("Plays3");
  await expect(stats).toContainText("Longest streak1 day");
  await expect(stats).not.toContainText("2023");
  await expect(page.getByRole("region", { name: "Activity" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");

  // A kind the guest may not use, or a calendar kind (Rewind's), falls back to the default in the page, and the
  // server refuses one the guest may not use anyway.
  for (const search of ["?timeframe=last-7-days", "?timeframe=year&anchor=2023"]) {
    await page.goto(`/${search}`);
    await expect(picker(page).getByRole("link", { name: "Year" })).toHaveAttribute(
      "aria-current",
      "true",
    );
  }
  expect((await page.request.get("/api/stats/totals?timeframe=last-7-days")).status()).toBe(403);
  expect((await page.request.get("/api/stats/heatmap?timeframe=all-time")).status()).toBe(403);

  // No admin control on the guest's pages: Settings is appearance and "Sign in" only.
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await expect(page.getByRole("region")).toHaveCount(1);
  await expect(page.getByRole("region", { name: "Appearance" })).toBeVisible();
  await admin.close();
});

test("with the heatmap on, a guest sees it and the streak dates", async ({ browser, page }) => {
  const admin = await browser.newPage();
  await signIn(admin);
  await setGuestAccess(admin.request, ["last-365-days", "all-time"], true);

  await page.goto("/?timeframe=all-time");
  await expect(
    page.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ }),
  ).toBeVisible();
  await expect(page.getByRole("region", { name: "All time" })).toContainText("14 Nov 2023");
  await admin.close();
});

test("the admin sees every period and the heatmap whatever guests may", async ({ page }) => {
  await signIn(page);
  await setGuestAccess(page.request, [], false);
  await page.goto("/?timeframe=all-time");
  await expect(picker(page).getByRole("link")).toHaveText([
    "Day",
    "Week",
    "Month",
    "Year",
    "All",
    "Custom",
  ]);
  await expect(
    page.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ }),
  ).toBeVisible();
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
});

test("a guest without periods gets one empty state", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Nothing to show yet" })).toBeVisible();
  await expect(picker(page)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "All time" })).toHaveCount(0);
});
