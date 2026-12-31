import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

import { csrf, signIn } from "./helpers";

// Runs in its own project after the import (3 listens of "E2E Artist" on 2023-11-14) and before the shared tests: it
// changes the guest access and puts the default back. The guest sees only what the admin allows, and the server
// refuses the rest (ADR-0012, ADR-0014). Nothing in the app can hide an entity, so the Go API test of admin and
// guest counts with a hidden artist (internal/api TestStatsThroughTheAPI) covers it.

// The default of a new installation (ADR-0034).
const rewind = {
  year: { enabled: true, unlimited: false, lookback: 5 },
  month: { enabled: true, unlimited: false, lookback: 12 },
  week: { enabled: false, unlimited: false, lookback: 4 },
  allTime: false,
  singleDays: false,
  listeningHabits: false,
};

async function setGuestAccess(
  request: APIRequestContext,
  timeframes: string[],
  heatmap: boolean,
  showMore = false,
  ofRewind: typeof rewind = rewind,
) {
  const r = await request.put("/api/settings/guest-access", {
    headers: csrf,
    data: { timeframes, heatmap, showMore, rewind: ofRewind },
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
  // the defaults (ADR-0014 amendment 2026-12-29)
  await setGuestAccess(page.request, ["last-30-days", "last-365-days", "all-time"], true);
  await page.close();
});

test("a guest sees only the allowed periods, no heatmap and no streak dates", async ({
  browser,
  page,
}) => {
  const admin = await browser.newPage();
  await signIn(admin);
  await setGuestAccess(admin.request, ["last-365-days", "all-time"], false);

  await page.goto("/?timeframe=all-time");
  await expect(picker(page).getByRole("link")).toHaveText(["Year", "All"]);
  const stats = page.getByRole("region", { name: "All time" });
  await expect(stats).toContainText("Plays3");
  await expect(stats).toContainText("Longest streak1 day");
  await expect(stats).not.toContainText("2023");
  await expect(page.getByRole("region", { name: "Activity" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");

  // A kind the guest may not use, or a calendar kind (Rewind's), falls back to the default in the page, and the
  // server refuses both: calendar kinds are never for guests.
  for (const search of ["?timeframe=last-7-days", "?timeframe=year&anchor=2023"]) {
    await page.goto(`/${search}`);
    await expect(picker(page).getByRole("link", { name: "Year" })).toHaveAttribute(
      "aria-current",
      "true",
    );
  }
  expect((await page.request.get("/api/stats/totals?timeframe=last-7-days")).status()).toBe(403);
  const year = "/api/stats/totals?timeframe=year&anchor=2023";
  expect((await page.request.get(year)).status()).toBe(403);
  expect((await admin.request.get(year)).status()).toBe(200);
  expect((await page.request.get("/api/stats/heatmap?timeframe=all-time")).status()).toBe(403);

  // No admin control on the guest's pages: Settings is appearance and "Sign in" only.
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await expect(page.getByRole("region")).toHaveCount(2);
  await expect(page.getByRole("region", { name: "Appearance" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Keyboard shortcuts" })).toBeVisible();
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

// ADR-0034: a guest opens the kinds of Rewind the admin allows, as far back, and never the period's first and last track.
test("a guest opens only the kinds of Rewind the admin allows", async ({ browser, page }) => {
  const admin = await browser.newPage();
  await signIn(admin);
  const off = { enabled: false, unlimited: false, lookback: 0 };
  const only = { ...rewind, month: off, week: off };
  await setGuestAccess(admin.request, [], true, false, {
    ...only,
    year: { enabled: true, unlimited: true, lookback: 0 },
  });
  const nav = page.getByRole("navigation", { name: "Main" });

  await page.goto("/rewind/2023");
  await expect(page.getByRole("heading", { level: 1, name: "2023" })).toBeVisible();
  await expect(page.getByRole("region", { name: "In numbers" })).toContainText("3");
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
  await expect(page.getByRole("region", { name: "Bookends" })).toHaveCount(0);
  await expect(nav.getByRole("link", { name: "Rewind" })).toHaveAttribute("aria-current", "page");
  await expect(
    page.getByRole("navigation", { name: "Kind of period" }).getByRole("link"),
  ).toHaveText(["Year"]);
  await admin.goto("/rewind/2023");
  await expect(admin.getByRole("region", { name: "Bookends" })).toBeVisible();

  await page.goto("/rewind/2023-11");
  await expect(page.getByRole("heading", { name: "This Rewind isn't available" })).toBeVisible();

  await setGuestAccess(admin.request, [], true, false, { ...only, year: off });
  await page.goto("/rewind");
  await expect(page.getByRole("heading", { name: "Rewind isn't available" })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Home" })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Rewind" })).toHaveCount(0);
  await admin.close();
});

// docs/design.md (Guest access): the card's three groups; "Show more (top 25)" lets guests open the top 25, which the
// server allows them too (GET /api/viewer's topListLimit).
test("the admin lets guests see the top 25 from the card", async ({ browser, page }) => {
  const admin = await browser.newPage();
  await signIn(admin);
  await setGuestAccess(admin.request, ["all-time"], true);
  expect((await (await page.request.get("/api/viewer")).json()).topListLimit).toBe(10);

  await admin.goto("/settings/guest-access");
  const card = admin.getByRole("region", { name: "Guest access" });
  await expect(card.getByRole("group", { name: "Overview periods" })).toBeVisible();
  await expect(card.getByRole("group")).toHaveCount(3);
  await expect(card.getByRole("group", { name: "Rewind", exact: true })).toBeVisible();
  await card
    .getByRole("group", { name: "Revealing details" })
    .getByRole("checkbox", { name: "Show more (top 25)" })
    .check();
  await card.getByRole("button", { name: "Save guest access" }).click();
  await expect(card.getByRole("status")).toHaveText("Guest access saved.");

  expect((await (await page.request.get("/api/viewer")).json()).topListLimit).toBe(25);
  // A chart longer than the overview's five, so the guest has more to see.
  await page.route(/\/api\/stats\/top-artists\?/, async (route) => {
    const limit = Number(new URL(route.request().url()).searchParams.get("limit"));
    const artists = Array.from({ length: limit }, (_, i) => ({
      rank: i + 1,
      id: i + 1,
      name: `Artist ${String(i + 1)}`,
      plays: 100 - i,
      durationMs: 0,
    }));
    await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 25, artists } });
  });
  await page.goto("/?timeframe=all-time");
  await page
    .getByRole("region", { name: "Top artists" })
    .getByRole("button", { name: "Show more top artists" })
    .click();
  await expect(page.getByRole("dialog", { name: "Top artists All time" })).toBeVisible();
  await expect(page.getByRole("dialog").getByRole("listitem")).toHaveCount(25);
  await admin.close();
});
