import { expect, test, type Page, type Route } from "@playwright/test";

import { expectSameGeometry, signIn, skeletonGeometry, type Box } from "./helpers";

// The overview with the keyboard alone (docs/design.md): the picker, the heatmap, "Show more". The imported export
// has 3 listens of "E2E Artist" on 2023-11-14; a chart of 60 artists is faked for "Show more".

const picker = (page: Page) => page.getByRole("navigation", { name: "Timeframe" });

async function press(page: Page, name: string, ...keys: string[]) {
  for (const key of keys) await page.keyboard.press(key);
  await expect(page.locator(":focus")).toHaveAccessibleName(name);
}

test("the picker works with the keyboard", async ({ page }) => {
  await signIn(page);
  await page.goto("/?timeframe=all-time");
  const year = picker(page).getByRole("link", { name: "Year" });
  await year.focus();
  await page.keyboard.press("Enter");
  await expect(year).toHaveAttribute("aria-current", "true");
  await expect(page).toHaveURL(/timeframe=year/);

  const thisYear = new Date().getFullYear();
  await page.getByRole("button", { name: "Previous year" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(new RegExp(`anchor=${String(thisYear - 1)}`));

  // The stepper's middle is a native input: a typed year is the period once Enter commits it, and focus stays.
  const input = page.getByRole("spinbutton", { name: "Year" });
  await input.focus();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("2023");
  await expect(page).toHaveURL(new RegExp(`anchor=${String(thisYear - 1)}`));
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/anchor=2023/);
  await expect(input).toBeFocused();
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");

  // The custom row: dates typed into the inputs, then Apply.
  const custom = picker(page).getByRole("link", { name: "Custom" });
  await custom.focus();
  await page.keyboard.press("Enter");
  await page.getByLabel("From", { exact: true }).fill("2023-11-01");
  await page.getByLabel("To", { exact: true }).fill("2023-11-30");
  await page.getByRole("button", { name: "Apply" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/from=2023-11-01&to=2023-11-30/);
  await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("Song 1");
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the picker is a dropdown", async ({ page }) => {
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const select = page.getByRole("combobox", { name: "Timeframe" });
    await expect(select).toBeVisible();
    await expect(picker(page)).toBeHidden();
    await select.focus();
    await select.selectOption({ label: "Any year" });
    await expect(page).toHaveURL(/timeframe=year/);
    await expect(page.getByRole("button", { name: "Previous year" })).toBeVisible();
  });
});

test.describe("on a phone, with long names", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("a streak's dates wrap inside their tile", async ({ page }) => {
    await signIn(page);
    await page.route(/\/api\/stats\/streaks\?/, (route) =>
      route.fulfill({
        json: {
          timeframe: { kind: "all-time", first: null, last: null },
          longest: { days: 156, first: "2026-07-02", last: "2026-12-04" },
          current: { days: 0, first: null, last: null },
          activeDays: 853,
          averageDailyPlays: 47.8,
        },
      }),
    );
    await page.goto("/?timeframe=all-time");
    const dates = page.locator("[data-streak-dates]").filter({ hasText: "2 Jul 2026" });
    await expect(dates).toBeVisible();
    const fits = await dates.evaluate((el) => {
      const tile = el.closest("dl > div");
      if (!tile) return false;
      const t = tile.getBoundingClientRect();
      const d = el.getBoundingClientRect();
      return el.scrollHeight <= el.clientHeight && d.bottom <= t.bottom - 8;
    });
    expect(fits).toBe(true);
  });

  test("a long name is cut short, the page never scrolls sideways", async ({ page }) => {
    await signIn(page);
    const long = "Hard To Imagine The Neighbourhood Ever Changing, The Deluxe Anniversary Edition";
    await page.route(/\/api\/stats\/top-artists\?/, (route) =>
      route.fulfill({
        json: {
          timeframe: { kind: "all-time" },
          total: 2,
          artists: [1, 2].map((rank) => ({
            rank,
            id: rank,
            name: long,
            plays: 3 - rank,
            durationMs: 0,
          })),
        },
      }),
    );
    for (const path of ["/?timeframe=all-time", "/top/artists?timeframe=all-time"]) {
      await page.goto(path);
      await expect(page.getByText(long).first()).toBeVisible();
      const width = await page.evaluate(() => document.documentElement.scrollWidth);
      expect(width, path).toBeLessThanOrEqual(390);
    }
  });
});

test("the heatmap is one tab stop and the arrows move its day", async ({ page }) => {
  await signIn(page);
  await page.goto("/?timeframe=all-time");
  const grid = page.getByRole("grid", { name: "Plays per day, the last 53 weeks" });
  await grid.focus();
  const tooltip = page.getByRole("tooltip");
  const active = async () =>
    page
      .locator(`[id="${(await grid.getAttribute("aria-activedescendant")) ?? ""}"]`)
      .getAttribute("aria-label");
  const today = await active();
  expect(today).toMatch(/: no plays$/);
  await expect(tooltip).toBeVisible();

  await page.keyboard.press("ArrowLeft"); // a week back
  const weekBack = await active();
  expect(weekBack).not.toBe(today);
  await page.keyboard.press("ArrowRight");
  expect(await active()).toBe(today);
  await page.keyboard.press("Home"); // this week's Monday
  expect(await active()).toMatch(/^Mon, /);
  await page.keyboard.press("End"); // back to today: no day after it
  expect(await active()).toBe(today);

  await page.keyboard.press("Tab"); // one stop: Tab leaves the grid
  await expect(grid).not.toBeFocused();
  await expect(tooltip).toHaveCount(0);
});

async function fakeArtists(route: Route) {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const offset = Number(url.searchParams.get("offset") ?? "0");
  const total = 60;
  const artists = Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) => {
    const rank = offset + i + 1;
    return { rank, id: rank, name: `Artist ${String(rank)}`, plays: 100 - rank, durationMs: 0 };
  });
  await route.fulfill({
    json: { timeframe: { kind: "all-time" }, total, artists },
  });
}

test("Show more and Show less with the keyboard", async ({ page }) => {
  await signIn(page);
  await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
  await page.goto("/?timeframe=all-time");
  const list = page.getByRole("region", { name: "Top artists" });
  await expect(list.getByRole("listitem")).toHaveCount(10);

  const more = list.getByRole("button", { name: "Show more" });
  await more.focus();
  await page.keyboard.press("Enter");
  await expect(list.getByRole("listitem")).toHaveCount(50);
  await expect(page.locator(":focus")).toContainText("Artist 11");
  await expect(list.getByRole("status")).toHaveText("Showing 50 of 60 artists");

  await press(page, "Show less", "Tab"); // rows have no tab stops: the next is the button
  await page.keyboard.press("Enter");
  await expect(list.getByRole("listitem")).toHaveCount(10);
  await expect(list.getByRole("status")).toHaveText("Showing 10 of 60 artists");

  await list.getByRole("link", { name: "View all artists" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { level: 1, name: "Top artists" })).toBeVisible();
  await expect(page).toHaveURL(/\/top\/artists\?timeframe=all-time/);
});

// ADR-0005: the overview's and the full chart's skeletons are their loaded layouts. A list's length follows its data
// (the export has 1 artist, the skeleton 10 rows), so a list card keeps its place and width, not its height; on a
// phone the cards stack, so only the first card's top is fixed.
function fixedParts(boxes: Record<string, Box>, stacked: boolean): Record<string, Box> {
  return Object.fromEntries(
    Object.entries(boxes).map(([name, b]) => {
      if (!name.startsWith("top-")) return [name, b];
      const keepY = !stacked || name === "top-artists" || name === "top-page";
      return [name, { ...b, height: 0, y: keepY ? b.y : 0 }];
    }),
  );
}

for (const viewport of [
  { width: 1280, height: 900 },
  { width: 390, height: 844 },
]) {
  test.describe(`at ${String(viewport.width)} px`, () => {
    test.use({ viewport });
    const stacked = viewport.width < 768;

    for (const [what, held, path] of [
      ["the statistics", /\/api\/stats\//, "/?timeframe=all-time"],
      ["the viewer and the statistics", /\/api\/(viewer|stats\/)/, "/?timeframe=all-time"],
      [
        "the viewer and the statistics of a custom range",
        /\/api\/(viewer|stats\/)/,
        "/?timeframe=custom&from=2023-11-01&to=2023-11-30",
      ],
    ] as const) {
      test(`the overview's skeleton has the loaded layout while ${what} load`, async ({ page }) => {
        await signIn(page);
        const got = await skeletonGeometry(page, path, held, async () => {
          await expect(page.getByRole("region", { name: "Top artists" })).toContainText(
            "E2E Artist",
          );
        });
        expectSameGeometry({
          loading: fixedParts(got.loading, stacked),
          ready: fixedParts(got.ready, stacked),
        });
      });
    }

    test("the full chart's skeleton has the loaded layout", async ({ page }) => {
      await signIn(page);
      const got = await skeletonGeometry(
        page,
        "/top/tracks?timeframe=all-time",
        /\/api\/stats\//,
        async () => {
          await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("Song 1");
        },
      );
      expectSameGeometry({
        loading: fixedParts(got.loading, stacked),
        ready: fixedParts(got.ready, stacked),
      });
    });
  });
}
