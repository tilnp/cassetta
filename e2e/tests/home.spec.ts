import { expect, type Locator, type Page, type Route } from "@playwright/test";

import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import {
  expectSameGeometry,
  geometry,
  settled,
  signIn,
  skeletonGeometry,
  type Box,
} from "./helpers";
import { contrast, decodePng, luminance } from "./png";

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
  await expect(page).toHaveURL(/timeframe=last-365-days/);
  await expect(page.getByRole("button", { name: /^Previous|^Next/ })).toHaveCount(0);
  await press(page, "Day", "Shift+Tab", "Shift+Tab", "Shift+Tab");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/timeframe=last-24-hours/);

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

// docs/design.md (Timeframe picker, owner 2026-12-15): the custom range is on the control's row, to its right, so the
// picker is as tall with it as without and the lists keep their space; on a phone it wraps to the next row.
for (const viewport of [
  { width: 1920, height: 930 },
  { width: 2560, height: 1300 },
]) {
  test(
    `the custom range is beside the picker at ${String(viewport.width)} px`,
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await signIn(page);
      await page.goto("/?timeframe=all-time");
      await expect(picker(page).getByRole("link", { name: "All" })).toBeVisible();
      const without = await page.locator("[data-geometry='picker']").boundingBox();
      await page.goto("/?timeframe=custom&from=2023-11-01&to=2023-11-30");
      const from = page.getByLabel("From", { exact: true });
      await expect(from).toHaveValue("2023-11-01");
      const box = async (l: Locator) => {
        const b = await l.boundingBox();
        if (!b) throw new Error("not shown");
        return b;
      };
      const nav = await box(picker(page));
      const centre = (b: Box) => b.y + b.height / 2;
      for (const control of [
        from,
        page.getByLabel("To", { exact: true }),
        page.getByRole("button", { name: "Apply" }),
      ]) {
        const b = await box(control);
        expect(Math.abs(centre(b) - centre(nav))).toBeLessThanOrEqual(1);
        expect(b.x).toBeGreaterThan(nav.x + nav.width);
      }
      const label = await box(page.getByText("From", { exact: true }));
      expect(label.x).toBeGreaterThan(nav.x + nav.width);
      const withCustom = await box(page.locator("[data-geometry='picker']"));
      expect(Math.abs(withCustom.height - (without?.height ?? NaN))).toBeLessThanOrEqual(0.5);
      expect(Math.abs(withCustom.y - (without?.y ?? NaN))).toBeLessThanOrEqual(0.5);
    },
  );
}

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the custom range wraps under the picker, never sideways", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.goto("/?timeframe=custom&from=2023-11-01&to=2023-11-30");
    const from = page.getByLabel("From", { exact: true });
    await expect(from).toHaveValue("2023-11-01");
    const nav = await picker(page).boundingBox();
    const input = await from.boundingBox();
    if (!nav || !input) throw new Error("not shown");
    expect(input.y).toBeGreaterThanOrEqual(nav.y + nav.height);
    for (const control of [from, page.getByLabel("To", { exact: true })]) {
      const b = await control.boundingBox();
      expect(b && b.x >= 0 && b.x + b.width <= 390).toBe(true);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      390,
    );
  });

  test("the picker's six segments share the width, all visible", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const links = picker(page).getByRole("link");
    await expect(links).toHaveCount(6);
    for (const link of await links.all()) {
      const box = await link.boundingBox();
      expect(box && box.x >= 0 && box.x + box.width <= 390).toBe(true);
    }
    await expect(page.getByRole("combobox", { name: "Timeframe" })).toHaveCount(0);
    await picker(page).getByRole("link", { name: "Year" }).click();
    await expect(page).toHaveURL(/timeframe=last-365-days/);
    const width = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(width).toBeLessThanOrEqual(390);
  });
});

test.describe("on a phone, with long names", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("a streak's dates wrap inside their column", LAYOUT, async ({ page }) => {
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
      const column = el.closest("dl");
      if (!column) return false;
      const c = column.getBoundingClientRect();
      const d = el.getBoundingClientRect();
      return el.scrollWidth <= el.clientWidth && d.left >= c.left && d.right <= c.right;
    });
    expect(fits).toBe(true);
  });

  test("a long name is cut short, the page never scrolls sideways", LAYOUT, async ({ page }) => {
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
    await page.goto("/?timeframe=all-time");
    await expect(page.getByText(long).first()).toBeVisible();
    const width = await page.evaluate(() => document.documentElement.scrollWidth);
    expect(width).toBeLessThanOrEqual(390);
  });
});

for (const viewport of [
  { width: 1920, height: 1080 },
  { width: 390, height: 844 },
]) {
  test.describe(`at ${String(viewport.width)} px`, () => {
    test.use({ viewport });

    // docs/design.md (Heatmap): as many weeks as fit, never a sideways scroll; the block of labels and grid centred
    // (equal margins), the footer aligned with it.
    test("the heatmap fits its card, centred, its footer aligned", LAYOUT, async ({ page }) => {
      await signIn(page);
      await page.goto("/?timeframe=all-time");
      const grid = page.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ });
      await expect(grid).toBeVisible();
      const m = await grid.evaluate((g) => {
        const card = g.closest("section");
        const block = g.parentElement?.parentElement;
        const footer = block?.lastElementChild;
        if (!card || !block || !footer) throw new Error("no heatmap card");
        const style = getComputedStyle(card);
        const c = card.getBoundingClientRect();
        const b = block.getBoundingClientRect();
        const f = footer.getBoundingClientRect();
        const left = c.left + parseFloat(style.paddingLeft) + parseFloat(style.borderLeftWidth);
        const right = c.right - parseFloat(style.paddingRight) - parseFloat(style.borderRightWidth);
        return {
          marginLeft: b.left - left,
          marginRight: right - b.right,
          footerLeft: f.left - b.left,
          footerRight: b.right - f.right,
          overflow: card.scrollWidth - card.clientWidth,
        };
      });
      expect(m.overflow).toBe(0);
      expect(m.marginLeft).toBeGreaterThanOrEqual(0);
      expect(Math.abs(m.marginLeft - m.marginRight)).toBeLessThanOrEqual(1);
      // Less than a week's column is left over on either side.
      expect(m.marginLeft + m.marginRight).toBeLessThan(14);
      expect(Math.abs(m.footerLeft)).toBeLessThanOrEqual(0.5);
      expect(Math.abs(m.footerRight)).toBeLessThanOrEqual(0.5);
      await expect(page.getByText(/^Current streak · \d+ days?$/)).toBeVisible();
    });
  });
}

// A maximized browser window on a 1920 × 1080 screen: its toolbars leave about 930 px (owner, 2026-12-14).
test.describe("on a 1920 × 930 desktop", () => {
  test.use({ viewport: { width: 1920, height: 930 } });

  // docs/design.md (Home): content 1,336 px; the top row's stats 2 : heatmap 3 with a 32 px gap.
  test("the top row is stats 2 : heatmap 3", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    await expect(page.getByRole("grid", { name: /^Plays per day/ })).toBeVisible();
    const stats = await page.getByRole("region", { name: "All time" }).boundingBox();
    const heatmap = await page.getByRole("region", { name: "Activity" }).boundingBox();
    if (!stats || !heatmap) throw new Error("no top row");
    expect(heatmap.x - (stats.x + stats.width)).toBeCloseTo(32, 0);
    expect(stats.width + 32 + heatmap.width).toBeCloseTo(1336, 0);
    expect(heatmap.width / stats.width).toBeCloseTo(1.5, 2);
    expect(heatmap.y).toBeCloseTo(stats.y, 0);
  });

  // docs/design.md (Lead entry, owner 2026-12-15): the artists' and albums' #1 is a square as wide as its column, and
  // in the dialog every list's #1 too, a short list's included.
  test(
    "the lead art is a square as wide as its column, on the overview and in the dialog",
    LAYOUT,
    async ({ page }) => {
      await signIn(page);
      let artists = fakeArtists;
      await page.route(/\/api\/stats\/top-artists\?/, (route) => artists(route));
      await page.route(/\/api\/stats\/top-releases\?/, fakeReleases);
      await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
      await page.goto("/?timeframe=all-time");
      const card = page.getByRole("region", { name: "Top artists" });
      await expect(card.getByRole("listitem")).toHaveCount(5);
      expectFullWidthSquare(await leadArt(card));
      expectFullWidthSquare(await leadArt(page.getByRole("region", { name: "Top albums" })));

      for (const kind of ["artists", "albums", "tracks"]) {
        await page.goto(`/?timeframe=all-time&top=${kind}`);
        const dialog = page.getByRole("dialog");
        await expect(dialog.getByRole("listitem")).toHaveCount(25);
        expectFullWidthSquare(await leadArt(dialog));
      }

      artists = artistsOf(3);
      await page.goto("/?timeframe=all-time&top=artists");
      const short = page.getByRole("dialog");
      await expect(short.getByRole("listitem")).toHaveCount(3);
      expectFullWidthSquare(await leadArt(short));
    },
  );

  // docs/design.md (Lead entry, layout A): the text over the art keeps 4.5 : 1, measured over a white cover, on the
  // overview (artists, albums with their artist) and in the dialog (the tracks' credit), in both themes.
  for (const scheme of ["light", "dark"] as const) {
    test(`the lead's text keeps 4.5 : 1 over a white cover: ${scheme}`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await signIn(page);
      await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
      await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
      await page.route(/\/api\/stats\/top-releases\?/, (route) =>
        route.fulfill({
          json: {
            timeframe: { kind: "all-time" },
            total: 1,
            releases: [
              {
                rank: 1,
                id: 1,
                name: "Album 1",
                plays: 1,
                durationMs: 0,
                artist: { id: 1, name: "Album Artist" },
                compilation: false,
              },
            ],
          },
        }),
      );
      await page.goto("/?timeframe=all-time");
      // Every list loaded and nothing still to come, so no cover is drawn anew after it is painted white.
      await expect(page.locator("main [data-lead]")).toHaveCount(2);
      await expect(
        page.getByRole("region", { name: "Top tracks" }).getByRole("listitem"),
      ).toHaveCount(10);
      await page.waitForLoadState("networkidle");
      const overview = await leadContrasts(page, page.locator("main"));
      expect(Object.keys(overview)).toEqual(
        expect.arrayContaining(["Artist 1", "99 plays", "Album 1", "Album Artist", "1 play"]),
      );
      for (const [name, ratio] of Object.entries(overview)) {
        expect(ratio, name).toBeGreaterThanOrEqual(4.5);
      }

      await page.goto("/?timeframe=all-time&top=tracks");
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      await page.waitForLoadState("networkidle");
      const inDialog = await leadContrasts(page, dialog);
      expect(Object.keys(inDialog)).toEqual(
        expect.arrayContaining(["Track 1", "Artist 1, Artist 2", "100 plays"]),
      );
      for (const [name, ratio] of Object.entries(inDialog)) {
        expect(ratio, name).toBeGreaterThanOrEqual(4.5);
      }
    });
  }
});

// The maximized browser windows the overview is measured in (owner, 2026-12-14 and 2026-12-15): on a 1920 × 1080
// screen the toolbars leave about 930 px, on a 2560 × 1440 one about 1300.
const DESKTOPS = [
  { width: 1920, height: 930 },
  { width: 2560, height: 1300 },
] as const;

// overviewHeight is the content's own height: the shell is at least the screen's height, so it is the lists' bottom
// and main's bottom padding (no footer, docs/design.md).
function overviewHeight(page: Page): Promise<number> {
  return page.evaluate(() => {
    const main = document.querySelector("main");
    const lists = document.querySelector("[data-geometry='top-tracks']");
    if (!main || !lists) throw new Error("no overview");
    return lists.getBoundingClientRect().bottom + parseFloat(getComputedStyle(main).paddingBottom);
  });
}

for (const viewport of DESKTOPS) {
  const size = `${String(viewport.width)} × ${String(viewport.height)}`;
  test.describe(`on a ${size} desktop`, () => {
    test.use({ viewport });

    // docs/design.md (Home, Fit): with full lists (five artists and albums, ten tracks with credits), for the admin
    // and a guest, with the heatmap and without, the overview is the pinned height (HEIGHT, within 1 px, so it can't
    // grow unnoticed) and doesn't scroll where that fits the window. At 1920 × 930 with the heatmap it scrolls a
    // little (owner, 2026-12-15: accepted).
    for (const admin of [true, false]) {
      for (const heatmap of [true, false]) {
        test(
          `the overview fits ${size}: ${admin ? "the admin" : "a guest"}, ${
            heatmap ? "with" : "without"
          } the heatmap`,
          LAYOUT,
          async ({ page }) => {
            if (admin) await signIn(page);
            if (!heatmap) await withoutHeatmap(page);
            await fullLists(page);
            await page.goto("/?timeframe=all-time");
            await expectFullLists(page);
            await expect(page.getByRole("button", { name: /^Listening time/ })).toBeVisible();
            if (heatmap)
              await expect(page.getByRole("grid", { name: /^Plays per day/ })).toBeVisible();
            const height = await overviewHeight(page);
            const pinned = HEIGHT[viewport.width]?.[heatmap ? "heatmap" : "none"] ?? NaN;
            expect(Math.abs(height - pinned), `height ${String(height)}`).toBeLessThanOrEqual(1);
            const scroll = await page.evaluate(() => document.documentElement.scrollHeight);
            if (pinned <= viewport.height) expect(scroll).toBe(viewport.height);
            else expect(Math.abs(scroll - height)).toBeLessThanOrEqual(1);
          },
        );
      }
    }

    // docs/design.md (Home, Top lists): the reference's 1 : 1 : 1.3 of the lists' width (24 px gaps), the artists'
    // and albums' rows 48 px; the tracks' rows a tenth of the lead's art (its column less the card's padding and
    // borders), the 8 px under it and four rows, so the three lists end level, at their cards' padding.
    test(`the three top lists end level at ${size}`, LAYOUT, async ({ page }) => {
      await signIn(page);
      await fullLists(page);
      await page.goto("/?timeframe=all-time");
      await expectFullLists(page);
      const width = (CONTENT[viewport.width] ?? NaN) - 2 * 32;
      const lead = (width - 2 * 24) / 3.3;
      const trackRow = (lead - 24 - 2 + 4 * 48) / 10;
      const cards = await listEnds(page.locator("[data-geometry^='top-']"));
      expect(cards).toHaveLength(3);
      const [artists, albums, tracks] = cards as [ListEnd, ListEnd, ListEnd];
      expect(artists.width).toBeCloseTo(lead, 0);
      expect(albums.width).toBeCloseTo(lead, 0);
      expect(tracks.width).toBeCloseTo(1.3 * lead, 0);
      // The owner's bound: the tracks never wider than 1.5 lead columns.
      expect(tracks.width / artists.width).toBeLessThanOrEqual(1.5);
      expect(albums.x - (artists.x + artists.width)).toBeCloseTo(24, 0);
      expect(tracks.x - (albums.x + albums.width)).toBeCloseTo(24, 0);
      for (const card of cards) {
        expect(Math.abs(card.last - artists.last), card.name).toBeLessThanOrEqual(1);
        expect(Math.abs(card.end - card.last), card.name).toBeLessThanOrEqual(1);
        const row = card === tracks ? trackRow : 48;
        expect(
          card.rows.every((h) => Math.abs(h - row) <= 0.5),
          `${card.name}: ${card.rows.join(", ")}`,
        ).toBe(true);
      }
    });
  });
}

// HEIGHT is the overview's height with full lists, the same for the admin and a guest (docs/design.md, Home, Fit).
const HEIGHT: Record<number, { heatmap: number; none: number }> = {
  1920: { heatmap: 946.3, none: 874.3 },
  2560: { heatmap: 970.5, none: 898.5 },
};

// CONTENT is main's width in each maximized window (docs/design.md, Scale on large screens): 87.5 rem to a 1920 px
// window, then an eighth of the extra width, to 92.5 rem at 2560 px; the type stays at the default size.
const CONTENT: Record<number, number> = { 1920: 1400, 2560: 1480 };

// docs/design.md (Scale on large screens): a large screen gets a wider content, not bigger type: the rail 64 px, main
// centred beside it with wide margins, and every part of the overview inside main's content box.
for (const viewport of DESKTOPS) {
  const size = `${String(viewport.width)} × ${String(viewport.height)}`;
  test(
    `at ${size} the content is ${String(CONTENT[viewport.width])} px, the rail 64 px, every part inside`,
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize(viewport);
      await signIn(page);
      await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
      await page.route(/\/api\/stats\/top-releases\?/, fakeReleases);
      await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
      await page.goto("/?timeframe=all-time");
      await expect(
        page.getByRole("region", { name: "Top tracks" }).getByRole("listitem"),
      ).toHaveCount(10);
      await expect(page.getByRole("grid", { name: /^Plays per day/ })).toBeVisible();
      await expect(page.getByRole("button", { name: /^Listening time/ })).toBeVisible();

      const rail = await page.getByRole("navigation", { name: "Main" }).boundingBox();
      expect(rail?.width).toBe(64);
      expect((await page.getByRole("banner").boundingBox())?.width).toBe(64);
      // The type is the browser's default size.
      expect(await page.evaluate(() => getComputedStyle(document.documentElement).fontSize)).toBe(
        "16px",
      );

      const main = await page.evaluate(() => {
        const el = document.querySelector("main");
        if (!el) throw new Error("no main");
        const r = el.getBoundingClientRect();
        const pad = parseFloat(getComputedStyle(el).paddingLeft);
        return {
          left: r.left,
          right: r.right,
          width: r.width,
          inner: [r.left + pad, r.right - pad],
        };
      });
      expect(main.width).toBeCloseTo(CONTENT[viewport.width] ?? NaN, 0);
      // Centred in the space beside the rail.
      expect(Math.abs(main.left - 64 - (viewport.width - main.right))).toBeLessThanOrEqual(1);

      const boxes = await geometry(page);
      expect(Object.keys(boxes)).toEqual(
        expect.arrayContaining([
          "stats",
          "heatmap",
          "picker",
          "top-artists",
          "top-albums",
          "top-tracks",
        ]),
      );
      const [left, right] = main.inner as [number, number];
      for (const [name, box] of Object.entries(boxes)) {
        expect(box.x, name).toBeGreaterThanOrEqual(left - 0.5);
        expect(box.x + box.width, name).toBeLessThanOrEqual(right + 0.5);
      }
      // No sideways scroll.
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(viewport.width);
    },
  );
}

// fullLists fakes the top lists with more entries than shown: five artists and albums, ten tracks with credits.
async function fullLists(page: Page) {
  await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
  await page.route(/\/api\/stats\/top-releases\?/, fakeReleases);
  await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
}

async function expectFullLists(page: Page) {
  for (const [name, n] of [
    ["Top artists", 5],
    ["Top albums", 5],
    ["Top tracks", 10],
  ] as const) {
    await expect(page.getByRole("region", { name }).getByRole("listitem")).toHaveCount(n);
  }
}

// A list's column: its box, where its last entry ends, where its column's content ends (a card's padding box, or the
// list itself in the dialog) and its rows' heights (the lead tile left out).
interface ListEnd extends Box {
  name: string;
  last: number;
  end: number;
  rows: number[];
}

// listEnds reads each column in one frame, once the page's animations are done: a card ([data-geometry]) or a
// dialog's column (an ol).
async function listEnds(columns: Locator): Promise<ListEnd[]> {
  await settle(columns.page());
  return columns.evaluateAll((els) =>
    els.map((el) => {
      const r = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      const items = [...el.querySelectorAll("li")];
      const last = items.at(-1)?.getBoundingClientRect().bottom ?? NaN;
      const end =
        el.tagName === "OL"
          ? r.bottom
          : r.bottom - parseFloat(style.paddingBottom) - parseFloat(style.borderBottomWidth);
      return {
        name: el.getAttribute("data-geometry") ?? `ranks from ${el.getAttribute("start") ?? "?"}`,
        x: r.x,
        y: r.y,
        width: r.width,
        height: r.height,
        last,
        end,
        rows: items
          .filter((li) => !li.hasAttribute("data-lead"))
          .map((li) => li.getBoundingClientRect().height),
      };
    }),
  );
}

// leadArt is a lead tile's art and its column (the list it is in), as boxes.
// settle waits for the page's finite animations (the dialog's entrance) to end; a skeleton's pulse never does.
async function settle(page: Page) {
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getTiming().iterations !== Infinity)
        .map((a) => a.finished),
    ),
  );
}

// Both are read in one frame, once the page's animations are done.
async function leadArt(scope: Locator): Promise<{ art: Box; column: Box }> {
  await settle(scope.page());
  return scope.locator("[data-lead]").evaluate((tile) => {
    const art = tile.querySelector("[data-lead-art]");
    if (!art) throw new Error("no lead art");
    const box = (el: Element) => {
      const r = el.getBoundingClientRect();
      return { x: r.x, y: r.y, width: r.width, height: r.height };
    };
    const column = tile.closest("ol");
    if (!column) throw new Error("no column");
    return { art: box(art), column: box(column) };
  });
}

// expectFullWidthSquare: the art is square and exactly as wide as its column, at its top (docs/design.md, Lead entry:
// no empty space beside it).
function expectFullWidthSquare({ art, column }: { art: Box; column: Box }) {
  expect(Math.abs(art.width - art.height)).toBeLessThanOrEqual(0.5);
  expect(Math.abs(art.x - column.x)).toBeLessThanOrEqual(0.5);
  expect(Math.abs(art.width - column.width)).toBeLessThanOrEqual(0.5);
  expect(Math.abs(art.y - column.y)).toBeLessThanOrEqual(0.5);
  expect(art.width).toBeGreaterThan(250);
}

// leadContrasts measures the lowest contrast of each lead tile's text in scope over a white cover (docs/design.md,
// Lead entry): it paints every cover white, notes each text's colour and hides the text, screenshots the gradient
// behind each text box, and composites the colour on that box's brightest pixel. It first checks a corner of the bare
// cover reads white, so the screenshot is read right. Returns one ratio per text, named by its text.
async function leadContrasts(page: Page, scope: Locator): Promise<Record<string, number>> {
  await settle(page);
  const texts = await scope.locator("[data-lead]").evaluateAll((tiles) => {
    const rgba = (color: string): number[] => {
      const ctx = document.createElement("canvas").getContext("2d");
      if (!ctx) throw new Error("no canvas");
      ctx.canvas.width = 1;
      ctx.canvas.height = 1;
      ctx.fillStyle = color;
      ctx.fillRect(0, 0, 1, 1);
      return [...ctx.getImageData(0, 0, 1, 1).data];
    };
    const found: { name: string; color: number[]; box: number[]; corner: number[] }[] = [];
    for (const tile of tiles) {
      const cover = tile.querySelector<HTMLElement>("[data-lead-art] > [aria-hidden]");
      const text = tile.querySelector("[data-lead-text]");
      if (!cover || !text) throw new Error("no lead art");
      cover.style.background = "#fff";
      cover.style.color = "transparent";
      const c = cover.getBoundingClientRect();
      for (const el of text.querySelectorAll<HTMLElement>("span")) {
        if (![...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim()))
          continue;
        if (el.closest(".sr-only")) continue;
        const r = el.getBoundingClientRect();
        found.push({
          name: el.textContent?.trim() ?? "",
          color: rgba(getComputedStyle(el).color),
          box: [r.x, r.y, r.width, r.height],
          corner: [c.x + 2, c.y + 2, 8, 8],
        });
        el.style.color = "transparent";
      }
    }
    return found;
  });
  expect(texts.length).toBeGreaterThan(0);
  const brightest = async ([x, y, width, height]: number[]) => {
    const png = await page.screenshot({
      clip: { x: x ?? 0, y: y ?? 0, width: width ?? 0, height: height ?? 0 },
    });
    const { data } = decodePng(png);
    let best = [0, 0, 0];
    for (let i = 0; i < data.length; i += 4) {
      const px = [data[i] ?? 0, data[i + 1] ?? 0, data[i + 2] ?? 0];
      if (luminance(px) > luminance(best)) best = px;
    }
    return best;
  };
  const ratios: Record<string, number> = {};
  for (const { name, color, box, corner } of texts) {
    expect(await brightest(corner)).toEqual([255, 255, 255]);
    const bg = await brightest(box);
    const [r = 0, g = 0, b = 0, a = 255] = color;
    const over = [r, g, b].map((v, i) => (v * a + (bg[i] ?? 0) * (255 - a)) / 255);
    ratios[name] = contrast(luminance(over), luminance(bg));
  }
  return ratios;
}

// The all-time stats' tiles in DOM order, grouped into rows by their top edge (docs/design.md, Home).
async function statRows(page: Page): Promise<{ label: string; x: number }[][]> {
  await expect(page.getByRole("button", { name: /^Listening time/ })).toBeVisible();
  const tiles = await page.locator("[data-geometry='stats'] dl > div").evaluateAll((divs) =>
    divs.map((d) => ({
      label: d.querySelector("dt")?.textContent ?? "",
      x: Math.round(d.getBoundingClientRect().x),
      y: Math.round(d.getBoundingClientRect().y),
    })),
  );
  const rows = new Map<number, { label: string; x: number }[]>();
  for (const t of tiles) rows.set(t.y, [...(rows.get(t.y) ?? []), { label: t.label, x: t.x }]);
  return [...rows.entries()].sort(([a], [b]) => a - b).map(([, r]) => r.sort((a, b) => a.x - b.x));
}

const labels = (rows: { label: string }[][]) => rows.map((r) => r.map((t) => t.label));

// A viewer answer without the heatmap (a guest's with guest_heatmap off), the rest as the server says.
async function withoutHeatmap(page: Page) {
  await page.route(/\/api\/viewer$/, async (route) => {
    const response = await route.fetch();
    const viewer = (await response.json()) as Record<string, unknown>;
    await route.fulfill({ response, json: { ...viewer, heatmap: false } });
  });
}

// docs/design.md (Home): the stats in the order minutes, plays, tracks, average daily plays, albums, days active,
// artists, longest streak, the longest streak always the bottom-right tile.
test.describe("the all-time stats", () => {
  test("beside the heatmap: 2 columns × 4 rows, row by row", LAYOUT, async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const rows = await statRows(page);
    expect(labels(rows)).toEqual([
      ["Listening time", "Plays"],
      ["Tracks", "Average daily plays"],
      ["Albums", "Days active"],
      ["Artists", "Longest streak"],
    ]);
    for (const row of rows) expect(row.map((t) => t.x)).toEqual(rows[0]?.map((t) => t.x));
  });

  // Without the heatmap the stats fill column by column (owner, 2026-12-15, review 8), so each column holds the pair
  // a row holds beside the heatmap.
  test(
    "without the heatmap on a wide desktop: 4 columns × 2 rows, column by column",
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize({ width: 1920, height: 1080 });
      await signIn(page);
      await withoutHeatmap(page);
      await page.goto("/?timeframe=all-time");
      const rows = await statRows(page);
      expect(labels(rows)).toEqual([
        ["Listening time", "Tracks", "Albums", "Artists"],
        ["Plays", "Average daily plays", "Days active", "Longest streak"],
      ]);
      expect(rows[1]?.map((t) => t.x)).toEqual(rows[0]?.map((t) => t.x));
    },
  );

  test(
    "without the heatmap on a narrower desktop: 3 × 3 by columns, the longest streak bottom right",
    LAYOUT,
    async ({ page }) => {
      // 900 px: the block is 788 px wide, under the 56 rem four columns need (from 1024 px it has them).
      await page.setViewportSize({ width: 900, height: 900 });
      await signIn(page);
      await withoutHeatmap(page);
      await page.goto("/?timeframe=all-time");
      const rows = await statRows(page);
      // The third column's first cell is empty.
      expect(labels(rows)).toEqual([
        ["Listening time", "Average daily plays"],
        ["Plays", "Albums", "Artists"],
        ["Tracks", "Days active", "Longest streak"],
      ]);
      const columns = rows[1]?.map((t) => t.x) ?? [];
      expect(columns).toHaveLength(3);
      expect(rows[0]?.map((t) => t.x)).toEqual(columns.slice(0, 2));
      expect(rows[2]?.map((t) => t.x)).toEqual(columns);
    },
  );

  // On a phone too (owner, 2026-12-15, review 7: no more 5 | 3 split): the desktop's 2 columns × 4 rows.
  for (const heatmap of [true, false]) {
    test(
      `on a phone, ${heatmap ? "with" : "without"} the heatmap: 2 columns × 4 rows, row by row`,
      LAYOUT,
      async ({ page }) => {
        await page.setViewportSize({ width: 390, height: 844 });
        await signIn(page);
        if (!heatmap) await withoutHeatmap(page);
        await page.goto("/?timeframe=all-time");
        const rows = await statRows(page);
        expect(labels(rows)).toEqual([
          ["Listening time", "Plays"],
          ["Tracks", "Average daily plays"],
          ["Albums", "Days active"],
          ["Artists", "Longest streak"],
        ]);
        for (const row of rows) expect(row.map((t) => t.x)).toEqual(rows[0]?.map((t) => t.x));
        // Each label under its figure, whatever the figure's length, so the skeleton keeps the loaded layout.
        const stacked = await page.locator("[data-geometry='stats'] dl > div").evaluateAll((divs) =>
          divs.map((d) => {
            // The listening time's figure and unit are inside its button; elsewhere the dd and the dt.
            const figure = (
              d.querySelector("button > span:nth-of-type(2)") ?? d.querySelector("dd")
            )?.getBoundingClientRect();
            const label = (
              d.querySelector("[data-unit]") ?? d.querySelector("dt")
            )?.getBoundingClientRect();
            return label && figure ? label.top >= figure.bottom - 1 : false;
          }),
        );
        expect(stacked).toEqual(Array(8).fill(true));
      },
    );
  }
});

// docs/design.md (Home, All-time stats): the listening time's figure is accent, no underline, at least 4.5 : 1 on the
// page in both schemes; a real button: the pointer cursor, the focus ring on keyboard focus.
for (const colorScheme of ["light", "dark"] as const) {
  test(`the listening time is accent and a button: ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const button = page.getByRole("button", { name: /^Listening time/ });
    await expect(button).toBeVisible();
    const look = await button.evaluate((b) => {
      const figure = b.querySelector("[data-figure]");
      if (!figure) throw new Error("no figure");
      const probe = document.createElement("span");
      probe.style.color = "var(--color-accent)";
      document.body.append(probe);
      const accent = getComputedStyle(probe).color;
      probe.remove();
      const rgb = (c: string) => (c.match(/[\d.]+/g) ?? []).slice(0, 3).map(Number);
      const lum = (c: string) => {
        const [r, g, bl] = rgb(c).map((v) => {
          const s = v / 255;
          return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
        });
        return 0.2126 * (r ?? 0) + 0.7152 * (g ?? 0) + 0.0722 * (bl ?? 0);
      };
      const style = getComputedStyle(figure);
      const bg = getComputedStyle(document.body).backgroundColor;
      const [hi, lo] = [lum(style.color), lum(bg)].sort((x, y) => y - x) as [number, number];
      return {
        color: style.color,
        accent,
        decoration: style.textDecorationLine,
        cursor: getComputedStyle(b).cursor,
        ratio: (hi + 0.05) / (lo + 0.05),
      };
    });
    expect(look.color).toBe(look.accent);
    expect(look.decoration).toBe("none");
    expect(look.cursor).toBe("pointer");
    expect(look.ratio).toBeGreaterThanOrEqual(4.5);
    // The focus ring on keyboard focus.
    await button.focus();
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Tab");
    await expect(button).toBeFocused();
    const outline = await button.evaluate((b) => {
      const s = getComputedStyle(b);
      return `${s.outlineStyle} ${s.outlineWidth}`;
    });
    expect(outline).toBe("solid 2px");
  });
}

test("the heatmap is one tab stop and the arrows move its day", async ({ page }) => {
  await signIn(page);
  await page.goto("/?timeframe=all-time");
  const grid = page.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ });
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

// tipPlace is the tooltip's box, its day's box and its lines, and whether it is a fixed child of the page's body (so no
// card clips it).
async function tipPlace(page: Page, cell: Locator) {
  const day = await cell.boundingBox();
  const tip = page.getByRole("tooltip");
  await expect(tip).toBeVisible();
  const box = await tip.boundingBox();
  const facts = await tip.evaluate((t) => ({
    floating: t.parentElement === document.body && getComputedStyle(t).position === "fixed",
    lines: [...t.children].map((line) => line.textContent),
  }));
  if (!day || !box) throw new Error("no box");
  return { day, box, ...facts };
}

// docs/design.md (Heatmap): the day's tooltip floats above the page over its square (above it, below only without
// room), centred on it but kept 8 px inside the window; two lines, the date without its weekday and the plays.
test.describe("the heatmap's tooltip", () => {
  test("on hover it floats above its day, in two lines", LAYOUT, async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    // Reduced motion: it appears in place at once, no instant's slide from a corner.
    await page.emulateMedia({ reducedMotion: "reduce" });
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const grid = page.getByRole("grid", { name: /^Plays per day/ });
    const monday = grid.getByRole("row").first().getByRole("gridcell").nth(20);
    await monday.hover();
    const t = await tipPlace(page, monday);
    expect(t.floating).toBe(true);
    expect(t.box.y + t.box.height).toBeLessThanOrEqual(t.day.y + 0.5);
    expect(Math.abs(t.box.x + t.box.width / 2 - (t.day.x + t.day.width / 2))).toBeLessThanOrEqual(
      1,
    );
    expect(t.lines).toHaveLength(2);
    expect(t.lines[0]).toMatch(/^\d{1,2} [A-Z][a-z]{2} \d{4}$/);
    expect(t.lines[1]).toMatch(/^[\d,]+ plays?$/);
    // The day's name keeps the weekday.
    expect(await monday.getAttribute("aria-label")).toMatch(/^Mon, /);
    await page.mouse.move(5, 5);
    await expect(page.getByRole("tooltip")).toHaveCount(0);
  });

  test("keyboard focus shows it and Esc closes it", async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await signIn(page);
    await page.goto("/?timeframe=all-time");
    const grid = page.getByRole("grid", { name: /^Plays per day/ });
    await grid.focus();
    await expect(page.getByRole("tooltip")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("tooltip")).toHaveCount(0);
    await expect(grid).toBeFocused();
    await page.keyboard.press("ArrowLeft");
    await expect(page.getByRole("tooltip")).toBeVisible();
  });

  test.describe("on a phone", () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

    test(
      "a tap shows it inside the window, a tap elsewhere closes it",
      LAYOUT,
      async ({ page }) => {
        await signIn(page);
        await page.goto("/?timeframe=all-time");
        const grid = page.getByRole("grid", { name: /^Plays per day/ });
        await grid.scrollIntoViewIfNeeded();
        // Today, the last square: centred, the tooltip would pass the window's right edge.
        const today = grid.getByRole("gridcell").last();
        await today.tap();
        const t = await tipPlace(page, today);
        expect(t.floating).toBe(true);
        expect(t.box.x).toBeGreaterThanOrEqual(8 - 0.5);
        expect(t.box.x + t.box.width).toBeLessThanOrEqual(390 - 8 + 0.5);
        expect(t.box.y).toBeGreaterThanOrEqual(0);
        expect(t.lines).toHaveLength(2);
        await page.getByRole("heading", { name: "All time" }).tap();
        await expect(page.getByRole("tooltip")).toHaveCount(0);
      },
    );
  });
});

// fakeTracks is a chart of 60 tracks, each with a two-artist credit (the sub-line every row has).
async function fakeTracks(route: Route) {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const tracks = Array.from({ length: limit }, (_, i) => ({
    rank: i + 1,
    id: i + 1,
    name: `Track ${String(i + 1)}`,
    plays: 100 - i,
    durationMs: 0,
    artist: { id: 1, name: "Artist 1" },
    credit: [
      { id: 1, name: "Artist 1" },
      { id: 2, name: "Artist 2" },
    ],
  }));
  await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 60, tracks } });
}

// fakeReleases is a chart of 60 albums, each with its album artist (the sub-line every row has).
async function fakeReleases(route: Route) {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const releases = Array.from({ length: limit }, (_, i) => ({
    rank: i + 1,
    id: i + 1,
    name: `Album ${String(i + 1)}`,
    plays: 100 - i,
    durationMs: 0,
    artist: { id: 1, name: "Album Artist" },
    compilation: false,
  }));
  await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 60, releases } });
}

// loud answers the overview with the largest numbers a long history can have, every third name far too long for its place.
async function loud(page: Page) {
  const timeframe = { kind: "all-time", first: null, last: null };
  const name = (what: string, i: number) =>
    `${what} ${String.fromCharCode(64 + i)}${i % 3 === 1 ? " and the Orchestra of Everything That Never Fits" : ""}`;
  const entries = Array.from({ length: 25 }, (_, i) => {
    const artist = { id: i + 1, name: name("Artist", i + 1) };
    return { rank: i + 1, id: i + 1, plays: 1_234_567, durationMs: 0, artist };
  });
  const artists = entries.map(({ artist, ...e }) => ({ ...e, name: artist.name }));
  const releases = entries.map((e) => ({ ...e, name: name("Album", e.id), compilation: false }));
  const tracks = entries.map((e) => ({ ...e, name: name("Track", e.id), credit: [e.artist] }));
  const answers: Record<string, (limit: number) => object> = {
    totals: () => ({
      plays: 1_234_567,
      durationMs: 207_407_340_000, // 3,456,789 minutes
      artists: 123_456,
      releases: 234_567,
      tracks: 345_678,
    }),
    streaks: () => ({
      longest: { days: 1234, first: "2022-09-28", last: "2026-02-12" },
      current: { days: 1234, first: "2022-09-28", last: "2026-02-12" },
      activeDays: 7300,
      averageDailyPlays: 1234.5,
    }),
    "top-artists": (limit) => ({ total: 60, artists: artists.slice(0, limit) }),
    "top-releases": (limit) => ({ total: 60, releases: releases.slice(0, limit) }),
    "top-tracks": (limit) => ({ total: 60, tracks: tracks.slice(0, limit) }),
  };
  await page.route(/\/api\/stats\//, async (route) => {
    const url = new URL(route.request().url());
    const answer = answers[url.pathname.split("/").at(-1) ?? ""];
    if (!answer) return route.continue();
    const limit = Number(url.searchParams.get("limit") ?? "10");
    await route.fulfill({ json: { timeframe, ...answer(limit) } });
  });
}

// docs/design.md (Long names): a name may be shortened, a figure, a date or a heading never, whatever the system's font.
for (const [from, to] of [
  [320, 880],
  [896, 1408],
  [1424, 1920],
] as const) {
  for (const heatmap of [true, false]) {
    test(
      `the overview's largest numbers fit from ${String(from)} to ${String(to)} px, ${heatmap ? "with" : "without"} the heatmap`,
      LAYOUT,
      async ({ page }) => {
        await signIn(page);
        await loud(page);
        if (!heatmap) await withoutHeatmap(page);
        await page.goto("/?timeframe=all-time");
        await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("1,234,567");
        const problems: Record<string, string[]> = {};
        for (let width = from; width <= to; width += 16) {
          await page.setViewportSize({ width, height: 900 });
          await settled(page);
          const found = await cutOff(page.getByRole("main"));
          if (found.length > 0) problems[width] = found;
        }
        expect(problems).toEqual({});
      },
    );
  }
}

test("the top 25's largest numbers fit at every width", LAYOUT, async ({ page }) => {
  await signIn(page);
  await loud(page);
  const problems: Record<string, string[]> = {};
  for (const top of ["artists", "tracks"]) {
    await page.goto(`/?timeframe=all-time&top=${top}`);
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("1,234,567");
    for (const width of [320, 360, 390, 768, 1024, 1280, 1440, 1920]) {
      await page.setViewportSize({ width, height: 900 });
      await settled(page);
      const found = await cutOff(dialog);
      if (found.length > 0) problems[`${top} ${String(width)}`] = found;
    }
  }
  expect(problems).toEqual({});
});

// artistsOf is a chart of total artists (fakeArtists: 60).
const artistsOf = (total: number) => async (route: Route) => {
  const url = new URL(route.request().url());
  const limit = Number(url.searchParams.get("limit") ?? "10");
  const offset = Number(url.searchParams.get("offset") ?? "0");
  const artists = Array.from({ length: Math.max(0, Math.min(limit, total - offset)) }, (_, i) => {
    const rank = offset + i + 1;
    return { rank, id: rank, name: `Artist ${String(rank)}`, plays: 100 - rank, durationMs: 0 };
  });
  await route.fulfill({
    json: { timeframe: { kind: "all-time" }, total, artists },
  });
};

const fakeArtists = artistsOf(60);

test("Show more is in the list's header and opens the top 25 by the address", async ({ page }) => {
  await signIn(page);
  await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
  await page.goto("/?timeframe=all-time");
  const list = page.getByRole("region", { name: "Top artists" });
  await expect(list.getByRole("listitem")).toHaveCount(5);

  const more = list.getByRole("button", { name: "Show more top artists" });
  await more.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\?timeframe=all-time&top=artists$/);
  await expect(list.getByRole("link", { name: /View all/ })).toHaveCount(0);
});

test("the top 25 opens from Show more; Esc, back and the close button close it", async ({
  page,
}) => {
  await signIn(page);
  await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
  await page.goto("/?timeframe=all-time");
  const more = page
    .getByRole("region", { name: "Top artists" })
    .getByRole("button", { name: "Show more top artists" });
  await more.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Top artists All time" });
  await expect(dialog).toBeVisible();
  await expect(page).toHaveURL(/\?timeframe=all-time&top=artists$/);
  await expect(dialog.getByRole("button", { name: "Close" })).toBeFocused();
  await expect(dialog.getByRole("listitem")).toHaveCount(25);

  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(/\?timeframe=all-time$/);
  await expect(more).toBeFocused();

  // Back closes it; forward or a reload opens it again.
  await page.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await page.goBack();
  await expect(dialog).toHaveCount(0);
  await page.goForward();
  await expect(dialog).toBeVisible();
  await page.reload();
  await expect(dialog).toBeVisible();
  // Opened by the address, closing removes the parameter in place.
  await dialog.getByRole("button", { name: "Close" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(/\?timeframe=all-time$/);
});

for (const viewport of [
  { width: 1920, height: 1080 },
  { width: 390, height: 844 },
]) {
  test.describe(`the top 25 at ${String(viewport.width)} px`, () => {
    test.use({ viewport });

    // docs/design.md ("Show more"): three columns of equal height (5 | 10 | 10), the first the lead's width, on a
    // desktop, each 0.2832 × the overview's content; full screen and one column on a phone.
    test("its columns follow the screen", LAYOUT, async ({ page }) => {
      await signIn(page);
      await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
      await page.goto("/?timeframe=all-time&top=artists");
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      await settle(page);
      const columns = await dialog
        .locator("ol")
        .evaluateAll((ols) => ols.map((ol) => ol.getBoundingClientRect().toJSON() as Box));
      expect(columns).toHaveLength(3);
      const [first, second, third] = columns as [Box, Box, Box];
      const box = await dialog.boundingBox();
      if (!box) throw new Error("no dialog");
      if (viewport.width >= 1024) {
        // Columns of 0.2832 × the overview's 1,400 px content (docs/design.md, "Show more"): 396.5 px, the dialog
        // three of them, two 24 px gaps and its body's 2 × 20 px padding, 1,277.4 px. It fits the window's height
        // with room to spare: 97 + (5 / 3) × 404.5 = 771.1 px tall, centred.
        const content = await page.evaluate(
          () => document.querySelector("main")?.getBoundingClientRect().width,
        );
        expect(content).toBeCloseTo(1400, 0);
        expect(box.width).toBeCloseTo(1277.4, 0);
        expect(first.width).toBeCloseTo(396.5, 0);
        expect(second.width).toBeCloseTo(396.5, 0);
        expect(third.width).toBeCloseTo(396.5, 0);
        expect(box.x + box.width / 2).toBeCloseTo(viewport.width / 2, 0);
        expect(first.height).toBeCloseTo(second.height, 0);
        expect(third.height).toBeCloseTo(second.height, 0);
        expect(second.y).toBeCloseTo(first.y, 0);
        expect(box.height).toBeCloseTo(771.1, 0);
        expect(box.y).toBeCloseTo((viewport.height - 771.1) / 2, 0);
        // The columns fill it: its body doesn't scroll.
        const scroll = await dialog.locator("[data-top-columns]").evaluate((el) => {
          const body = el.closest(".overflow-y-auto");
          return body ? body.scrollHeight - body.clientHeight : NaN;
        });
        expect(scroll).toBe(0);
      } else {
        expect(box.width).toBeCloseTo(viewport.width, 0);
        expect(box.height).toBeCloseTo(viewport.height, 0);
        expect(second.x).toBeCloseTo(first.x, 0);
        expect(second.y).toBeGreaterThan(first.y + first.height - 1);
        const width = await page.evaluate(() => document.documentElement.scrollWidth);
        expect(width).toBeLessThanOrEqual(viewport.width);
      }
    });
  });
}

// docs/design.md ("Show more"): a click on the scrim closes the dialog, a drag that only ends there doesn't (selecting a
// name past the edge). Only a browser finds a drag's click target.
test("the top 25 stays open when a drag from inside ends on the scrim", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await signIn(page);
  await page.route(/\/api\/stats\/top-artists\?/, artistsOf(60));
  await page.goto("/?timeframe=all-time&top=artists");
  const dialog = page.getByRole("dialog");
  const name = await dialog.getByText("Artist 7", { exact: true }).boundingBox();
  if (!name) throw new Error("no box");
  await page.mouse.move(name.x + 5, name.y + 5);
  await page.mouse.down();
  await page.mouse.move(20, 500, { steps: 5 });
  await page.mouse.up();
  await expect(page).toHaveURL(/top=artists/);
  await expect(dialog).toBeVisible();
  await page.mouse.click(20, 500);
  await expect(dialog).toHaveCount(0);
});

// On a wide screen the tracks' Show more is beside the dialog it opens, so a double click's second click is on the scrim.
test("a double click on Show more leaves the top 25 open", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await signIn(page);
  await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
  await page.goto("/?timeframe=all-time");
  const more = await page.getByRole("button", { name: "Show more top tracks" }).boundingBox();
  if (!more) throw new Error("no box");
  const [x, y] = [more.x + more.width / 2, more.y + more.height / 2];
  await page.mouse.click(x, y);
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await page.mouse.down({ clickCount: 2 }); // the second click of a person's double click
  await page.mouse.up({ clickCount: 2 });
  await expect(page).toHaveURL(/top=tracks/);
  await expect(dialog).toBeVisible();
  await page.mouse.click(x, y);
  await expect(dialog).toHaveCount(0);
});

// docs/design.md ("Show more"): on a phone the dialog's header is as before review 9, its padding around the close
// button (40 px on a touch screen): only from 1024 px is it a fixed 57 px, which the dialog's width counts on.
test.describe("the top 25 on a touch phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

  test("its header grows with the close button", async ({ page }) => {
    await signIn(page);
    await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
    await page.goto("/?timeframe=all-time&top=artists");
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("listitem")).toHaveCount(25);
    expect(await page.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
    const header = await dialog
      .getByRole("heading")
      .evaluate((h) => h.parentElement?.getBoundingClientRect().height);
    expect((await dialog.getByRole("button", { name: "Close" }).boundingBox())?.height).toBeCloseTo(
      40,
      1,
    );
    expect(header).toBeCloseTo(12 + 40 + 12 + 1, 1);
  });
});

// docs/design.md ("Show more"): every pair of adjacent entries has the same separator; in one column (a phone) that
// includes ranks 5 | 6 and 15 | 16, where a desktop column starts (and has none above its first row).
for (const viewport of [
  { width: 390, height: 844 },
  { width: 1920, height: 930 },
]) {
  test(`the top 25's separators at ${String(viewport.width)} px`, LAYOUT, async ({ page }) => {
    await page.setViewportSize(viewport);
    await signIn(page);
    await fullLists(page);
    await page.goto("/?timeframe=all-time&top=artists");
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("listitem")).toHaveCount(25);
    const borders = await dialog
      .getByRole("listitem")
      .evaluateAll((lis) => lis.map((li) => getComputedStyle(li).borderTopWidth));
    const columnStart = (i: number) => i === 5 || i === 15;
    const expected = borders.map((_, i) =>
      i === 0 || (viewport.width >= 1024 && columnStart(i)) ? "0px" : "1px",
    );
    expect(borders).toEqual(expected);
  });
}

// TOP_COLUMN is a dialog column's width in each window and what bounds it (docs/design.md, "Show more"): 0.2832 ×
// the overview's content ("content": 396.5 px at 1920 px, 419.1 px at 2560 px, the dialog three columns and its
// padding and gaps, 88 px); where that is too tall for the window with 32 px above and below, 0.6 × (height − 64 −
// 57 − 40) − 8 (the header 57 px, the body's padding 40 px; "height"); where the dialog would be wider than the
// window less 64 px, that, its padding and gaps out, in thirds ("width": 1,277.4 px is more than 1280 − 64).
const TOP_COLUMN: Record<string, { column: number; bound: "content" | "height" | "width" }> = {
  "1920 × 930": { column: 396.5, bound: "content" },
  "2560 × 1300": { column: 419.1, bound: "content" },
  "1920 × 800": { column: 375.4, bound: "height" },
  "1280 × 900": { column: 376, bound: "width" },
};

// docs/design.md ("Show more"): the dialog's three columns end level, for every list: the first's square art (as
// wide as the column) and four rows are as tall as ten rows, every row a sixth of a column and the 8 px under the
// art; the columns equal, each 0.2832 × the overview's content where the window allows it, else as large as it allows
// with 32 px from its edges; it fits the window, its body not scrolling. At 1920 × 930 and 2560 × 1300 the content
// bounds it, at 1920 × 800 the height, at 1280 × 900 the window's width.
for (const viewport of [...DESKTOPS, { width: 1920, height: 800 }, { width: 1280, height: 900 }]) {
  const size = `${String(viewport.width)} × ${String(viewport.height)}`;
  test(`the top 25's columns end level at ${size}`, LAYOUT, async ({ page }) => {
    await page.setViewportSize(viewport);
    await signIn(page);
    await fullLists(page);
    for (const kind of ["artists", "albums", "tracks"]) {
      await page.goto(`/?timeframe=all-time&top=${kind}`);
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      const columns = await listEnds(dialog.locator("ol"));
      expect(columns, kind).toHaveLength(3);
      const [first, second, third] = columns as [ListEnd, ListEnd, ListEnd];
      expect(second.width, kind).toBeCloseTo(first.width, 1);
      expect(third.width, kind).toBeCloseTo(first.width, 1);
      const expected = TOP_COLUMN[size];
      if (!expected) throw new Error(`no column for ${size}`);
      expect(first.width, kind).toBeCloseTo(expected.column, 0);
      const row = (first.width + 8) / 6;
      const box = await dialog.boundingBox();
      if (!box) throw new Error("no dialog");
      expect(box.y >= 0 && box.y + box.height <= viewport.height, kind).toBe(true);
      expect(box.x + box.width / 2, kind).toBeCloseTo(viewport.width / 2, 0);
      // Always at least 32 px from the window's edges; exactly that on the side that bounds it, else three columns
      // of 0.2832 × the overview's content (main's max-width, behind the dialog: the content where the window is wide
      // enough), its gaps and padding (88 px) wide.
      expect(box.x, kind).toBeGreaterThanOrEqual(31.5);
      expect(box.y, kind).toBeGreaterThanOrEqual(31.5);
      expect(viewport.height - box.y - box.height, kind).toBeGreaterThanOrEqual(31.5);
      const content = await page.evaluate(() => {
        const main = document.querySelector("main");
        return main ? parseFloat(getComputedStyle(main).maxWidth) : NaN;
      });
      const wide = 3 * 0.2832 * content + 88;
      if (expected.bound === "content") expect(box.width, kind).toBeCloseTo(wide, 0);
      else expect(box.width, kind).toBeLessThan(wide - 1);
      if (expected.bound === "height") expect(box.y, kind).toBeCloseTo(32, 0);
      if (expected.bound === "width") expect(box.x, kind).toBeCloseTo(32, 0);
      const body = await dialog.locator("[data-top-columns]").evaluate((el) => {
        // The body: the nearest ancestor that scrolls.
        let scroller = el.parentElement;
        while (scroller && getComputedStyle(scroller).overflowY !== "auto")
          scroller = scroller.parentElement;
        return scroller ? scroller.scrollHeight - scroller.clientHeight : NaN;
      });
      expect(body, kind).toBe(0);
      for (const column of columns) {
        expect(
          Math.abs(column.last - (columns[0]?.last ?? NaN)),
          `${kind} ${column.name}`,
        ).toBeLessThanOrEqual(1);
        expect(Math.abs(column.end - column.last), `${kind} ${column.name}`).toBeLessThanOrEqual(1);
        expect(
          column.rows.every((h) => Math.abs(h - row) <= 0.5),
          `${kind} ${column.name}`,
        ).toBe(true);
      }
      expectFullWidthSquare(await leadArt(dialog));
    }
  });
}

// docs/design.md (ranked rows, Lead entry): a name too long for the bigger dialog's column still keeps one line with
// an ellipsis; its full text is the hover's (`title`) and stays in the accessibility tree, the lead tile's overlaid
// name and sub-line too.
test(
  "a long name in the top 25 is cut, its full text on hover and in the accessible text",
  LAYOUT,
  async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 930 });
    await signIn(page);
    const name = (rank: number) =>
      `${"A Remarkably Long Album Title That Keeps Going ".repeat(2)}${String(rank)}`;
    const artist =
      "The Extremely Long Named Philharmonic Orchestra and Choir of Somewhere Far Away";
    await page.route(/\/api\/stats\/top-releases\?/, async (route) => {
      const releases = Array.from({ length: 25 }, (_, i) => ({
        rank: i + 1,
        id: i + 1,
        name: name(i + 1),
        plays: 100 - i,
        durationMs: 0,
        artist: { id: 1, name: artist },
        compilation: false,
      }));
      await route.fulfill({ json: { timeframe: { kind: "all-time" }, total: 60, releases } });
    });
    await page.goto("/?timeframe=all-time&top=albums");
    const dialog = page.getByRole("dialog");
    const items = dialog.getByRole("listitem");
    await expect(items).toHaveCount(25);
    await settle(page);
    for (const [rank, item] of [
      [1, items.first()],
      [7, items.nth(6)],
    ] as const) {
      for (const text of [name(rank), artist]) {
        const line = item.getByText(text, { exact: true });
        const cut = await line.evaluate((el) => ({
          cut: el.scrollWidth > el.clientWidth,
          overflow: getComputedStyle(el).textOverflow,
          lines: Math.round(
            el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight),
          ),
        }));
        expect(cut, `${String(rank)}: ${text}`).toEqual({
          cut: true,
          overflow: "ellipsis",
          lines: 1,
        });
        await expect(line).toHaveAttribute("title", text);
        // Whole, and once: the title doesn't make a screen reader say it twice.
        expect((await item.ariaSnapshot()).split(text).length - 1, `${String(rank)}: ${text}`).toBe(
          1,
        );
      }
    }
  },
);

// RowParts is a ranked row's measured parts (docs/design.md, Ranked list rows): its height, padding and gap, the
// thumbnail's box and its centre's offset from the row's, and the font sizes of the rank, name, sub-line and plays
// (the name's line height too). A skeleton row has no text: its bars' heights instead.
interface RowParts {
  row: number;
  pad: number;
  gap: number;
  art: { width: number; height: number; offset: number };
  rank: { width: number; font: number } | null;
  name: number;
  nameLine: number;
  sub: number;
  plays: number;
}

async function rowParts(row: Locator): Promise<RowParts> {
  return row.evaluate((li) => {
    const box = (el: Element) => el.getBoundingClientRect();
    const font = (el: Element | null | undefined) =>
      el ? parseFloat(getComputedStyle(el).fontSize) : NaN;
    const height = (el: Element | null | undefined) => (el ? box(el).height : NaN);
    const style = getComputedStyle(li);
    const skeleton = li.querySelector("[data-skeleton='top-row']");
    const art = skeleton ?? li.querySelector(":scope > [aria-hidden='true']");
    if (!art) throw new Error("no thumbnail");
    const rank = li.querySelector("[data-rank]");
    const text = li.querySelector(":scope > .flex-col");
    const last = li.lastElementChild;
    const centre = (el: Element) => box(el).y + box(el).height / 2;
    return {
      row: box(li).height,
      pad: parseFloat(style.paddingLeft),
      gap: parseFloat(style.columnGap),
      art: { width: box(art).width, height: box(art).height, offset: centre(art) - centre(li) },
      rank: rank ? { width: box(rank).width, font: font(rank) } : null,
      // A skeleton's bars stand in for the text: the name's bar its font size tall, the others the rank's.
      name: skeleton ? height(text?.children[0]) : font(text?.children[0]),
      nameLine: skeleton ? NaN : parseFloat(getComputedStyle(text?.children[0] ?? li).lineHeight),
      sub: skeleton ? height(text?.children[1]) : font(text?.children[1]),
      plays: skeleton ? height(last) : font(last),
    };
  });
}

// docs/design.md (Ranked list rows, "Show more"): from 1024 px the dialog's rows keep the overview's track-row text,
// gap and padding (rank 12 px in 20 px, name 14 px over 20 px, sub-line and plays 13 px, gap 12 px, padding 4 px);
// only the thumbnail is larger, a 46 px square (the overview's 40 px), vertically centred. At 1920 × 930 a row is
// (396.5 + 8) / 6 = 67.4 px. Its skeleton's rows the same (the bars 14 px and 12 px); the overview's and a phone's
// rows keep the 40 px thumbnail. The #1 tile's overlaid text is the overview's #1 tile's.
test.describe("the top 25's rows at 1920 × 930", () => {
  test.use({ viewport: { width: 1920, height: 930 } });
  const row = (396.48 + 8) / 6;

  function expectRow(parts: RowParts, what: string, skeleton = false) {
    expect(parts.row, what).toBeCloseTo(row, 1);
    expect(parts.art.width, what).toBeCloseTo(46, 1);
    expect(parts.art.height, what).toBeCloseTo(46, 1);
    expect(Math.abs(parts.art.offset), what).toBeLessThanOrEqual(0.5);
    expect({ pad: parts.pad, gap: parts.gap, rankWidth: parts.rank?.width }, what).toEqual({
      pad: 4,
      gap: 12,
      rankWidth: 20,
    });
    expect(parts.name, what).toBe(14);
    // An artist has no sub-line.
    if (what.startsWith("artists")) expect(parts.sub, what).toBeNaN();
    else expect(parts.sub, what).toBe(skeleton ? 12 : 13);
    expect(parts.plays, what).toBe(skeleton ? 12 : 13);
    if (!skeleton) {
      expect(parts.rank?.font, what).toBe(12);
      expect(parts.nameLine, what).toBe(20);
    }
  }

  test(
    "keep the overview's text, gap and padding, a 46 px thumbnail, every list",
    LAYOUT,
    async ({ page }) => {
      await signIn(page);
      await fullLists(page);
      for (const kind of ["artists", "albums", "tracks"]) {
        await page.goto(`/?timeframe=all-time&top=${kind}`);
        const dialog = page.getByRole("dialog");
        await expect(dialog.getByRole("listitem")).toHaveCount(25);
        await settle(page);
        for (const n of [1, 6, 24])
          expectRow(
            await rowParts(dialog.getByRole("listitem").nth(n)),
            `${kind} ${String(n + 1)}`,
          );
      }
    },
  );

  test("their skeleton's rows are the same", LAYOUT, async ({ page }) => {
    await signIn(page);
    // Never answered: the dialog keeps its skeleton.
    await page.route(/\/api\/stats\/top-tracks\?/, () => undefined);
    await page.goto("/?timeframe=all-time&top=tracks");
    const dialog = page.getByRole("dialog");
    const rows = dialog.locator("li:has([data-skeleton='top-row'])");
    await expect(rows).toHaveCount(24);
    for (const n of [0, 4, 23])
      expectRow(await rowParts(rows.nth(n)), `skeleton ${String(n)}`, true);
  });

  test("the #1 tile's text is the overview's #1 tile's, every list", async ({
    page,
    browserName,
  }) => {
    // The lead's name, sub-line and plays: font size, weight and line height.
    const leadText = (lead: Locator) =>
      lead.locator("[data-lead-text]").evaluate((el) => {
        const style = (e: Element | null | undefined) => {
          if (!e) return null;
          const s = getComputedStyle(e);
          return `${s.fontSize} ${s.fontWeight} / ${s.lineHeight}`;
        };
        const [name, sub] = Array.from(el.querySelectorAll("[title]"));
        return { name: style(name), sub: style(sub), plays: style(el.lastElementChild) };
      });
    await signIn(page);
    await fullLists(page);
    await page.goto("/?timeframe=all-time");
    await expectFullLists(page);
    const overview = await leadText(
      page.getByRole("region", { name: "Top albums" }).locator("[data-lead]"),
    );
    expect(overview).toEqual({
      name: "20px 600 / 28px",
      sub: expect.stringMatching(/^13px 400 \/ /),
      plays: expect.stringMatching(/^13px 500 \/ /),
    });
    // 13 px × 1.42857: Firefox rounds it to 18.5667px and WebKit writes 18.571428px, so those two get 0.01 px of room.
    const room = browserName === "chromium" ? 0 : 0.01;
    for (const text of [overview.sub, overview.plays])
      expect(Math.abs(parseFloat(text?.split(" / ")[1] ?? "") - 18.5714)).toBeLessThanOrEqual(room);
    for (const kind of ["artists", "albums", "tracks"]) {
      await page.goto(`/?timeframe=all-time&top=${kind}`);
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      const got = await leadText(dialog.locator("[data-lead]"));
      // An artist has no sub-line.
      expect(got, kind).toEqual(kind === "artists" ? { ...overview, sub: null } : overview);
    }
  });

  test("the overview's rows keep their sizes", LAYOUT, async ({ page }) => {
    await signIn(page);
    await fullLists(page);
    await page.goto("/?timeframe=all-time");
    await expectFullLists(page);
    for (const name of ["Top artists", "Top tracks"]) {
      const parts = await rowParts(page.getByRole("region", { name }).getByRole("listitem").nth(2));
      expect(parts.art, name).toEqual(expect.objectContaining({ width: 40, height: 40 }));
      expect(
        { pad: parts.pad, gap: parts.gap, name: parts.name, plays: parts.plays },
        name,
      ).toEqual({
        pad: 4,
        gap: 12,
        name: 14,
        plays: 13,
      });
    }
  });
});

// docs/design.md (Ranked list rows, "Show more"): where the window narrows the dialog's columns (from 1024 px to
// about 1,340 px), the rows shrink with them, and the thumbnail with the row: 0.72 of it (the overview's top-track
// share), never more than 46 px nor less than the overview's 40 px, so it never nearly fills its row. At 1024 × 768
// the dialog is the window less 64 px (960 px), its columns 290.7 px, its rows (290.7 + 8) / 6 = 49.8 px: the
// thumbnail 40 px, 0.8 of the row (the overview's artist and album rows: 0.83).
test.describe("the top 25's rows in a 1024 px window", () => {
  test.use({ viewport: { width: 1024, height: 768 } });

  test(
    "keep their thumbnail a share of the row, at least the overview's 40 px",
    LAYOUT,
    async ({ page }) => {
      await signIn(page);
      await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
      await page.goto("/?timeframe=all-time&top=tracks");
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(25);
      await settle(page);
      const row = (290.67 + 8) / 6;
      for (const n of [1, 6, 24]) {
        const parts = await rowParts(dialog.getByRole("listitem").nth(n));
        expect(parts.row, String(n)).toBeCloseTo(row, 1);
        expect(parts.art.width, String(n)).toBeCloseTo(40, 1);
        expect(parts.art.height, String(n)).toBeCloseTo(40, 1);
        expect(Math.abs(parts.art.offset), String(n)).toBeLessThanOrEqual(0.5);
        expect(parts.art.height / parts.row, String(n)).toBeLessThan(0.83);
      }
    },
  );
});

test.describe("the top 25's rows on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("keep the overview's sizes", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
    await page.goto("/?timeframe=all-time&top=artists");
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("listitem")).toHaveCount(25);
    const parts = await rowParts(dialog.getByRole("listitem").nth(6));
    expect(parts.art).toEqual(expect.objectContaining({ width: 40, height: 40 }));
    expect({
      row: parts.row,
      pad: parts.pad,
      gap: parts.gap,
      rank: parts.rank,
      name: parts.name,
      nameLine: parts.nameLine,
      plays: parts.plays,
    }).toEqual({
      row: 48,
      pad: 4,
      gap: 12,
      rank: { width: 20, font: 12 },
      name: 14,
      nameLine: 20,
      plays: 13,
    });
  });
});

// docs/design.md ("Show more"): the dialog never gets narrower than 21 rem columns (68.5 rem in all); a window too
// short for those (1280 × 700) scrolls the body, the dialog 32 px from the window's top and bottom, the columns
// still level.
test("in a short window the top 25 keeps 21 rem columns and scrolls", LAYOUT, async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 700 });
  await signIn(page);
  await fullLists(page);
  await page.goto("/?timeframe=all-time&top=tracks");
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("listitem")).toHaveCount(25);
  const columns = await listEnds(dialog.locator("ol"));
  for (const column of columns)
    expect(Math.abs(column.last - (columns[0]?.last ?? NaN)), column.name).toBeLessThanOrEqual(1);
  const box = await dialog.boundingBox();
  expect(box?.width).toBeCloseTo(1096, 0);
  expect(box?.y).toBeCloseTo(32, 0);
  expect(box?.height).toBeCloseTo(700 - 64, 0);
  const body = await dialog.locator("[data-top-columns]").evaluate((el) => {
    const scroller = el.closest(".overflow-y-auto");
    if (!scroller) throw new Error("no body");
    return {
      scroll: scroller.scrollHeight - scroller.clientHeight,
      // The columns share the body's width less its padding (2 × 20 px) and two 24 px gaps: 336 px where the
      // scrollbar takes no room (as here, headless), less a third of a scrollbar's width where it does.
      column: (scroller.clientWidth - 40 - 48) / 3,
    };
  });
  expect(body.scroll).toBeGreaterThan(20);
  expect(body.column).toBeLessThanOrEqual(336);
  expect(body.column).toBeGreaterThan(330);
  for (const column of columns) expect(column.width, column.name).toBeCloseTo(body.column, 0);
});

// ADR-0005: the overview's skeleton is its loaded layout. A list's length follows its data
// (the export has 1 artist, the skeleton 10 rows), so a list card keeps its place and width, not its height; on a
// phone the cards stack, so only the first card's top is fixed.
function fixedParts(boxes: Record<string, Box>, stacked: boolean): Record<string, Box> {
  return Object.fromEntries(
    Object.entries(boxes).map(([name, b]) => {
      if (!name.startsWith("top-")) return [name, b];
      const keepY = !stacked || name === "top-artists";
      return [name, { ...b, height: 0, y: keepY ? b.y : 0 }];
    }),
  );
}

for (const viewport of [
  { width: 1280, height: 900 },
  { width: 390, height: 844 },
  { width: 320, height: 700 }, // where the heatmap's legend goes under its streak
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
      test(
        `the overview's skeleton has the loaded layout while ${what} load`,
        LAYOUT,
        async ({ page }) => {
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
        },
      );
    }
  });
}

// The line under the heatmap is one or two lines tall by the card's width alone: the longest streak must fit where it is one.
for (const width of [336, 360, 376, 390, 400]) {
  test(
    `the heatmap's skeleton is as tall with a long streak at ${String(width)} px`,
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize({ width, height: 844 });
      await signIn(page);
      await page.route(/\/api\/stats\/streaks/, async (route) => {
        const response = await route.fetch();
        const streak = { days: 1234, first: "2023-01-01", last: "2026-05-18" };
        await route.fulfill({ response, json: { ...(await response.json()), current: streak } });
      });
      const got = await skeletonGeometry(
        page,
        "/?timeframe=all-time",
        /\/stats\/heatmap/,
        async () => {
          await expect(page.getByText("Current streak · 1,234 days")).toBeVisible();
        },
      );
      expect(got.ready["heatmap"]?.height).toBeCloseTo(got.loading["heatmap"]?.height ?? NaN, 0);
    },
  );
}

// The system font decides how wide a label is: with a wide one, a figure's block must not push its label onto a line of
// its own where the loaded figure doesn't. WCAG 1.4.12's letter spacing stands in for such a font on every machine (an
// adopted style sheet, which the CSP allows).
test("the stats' skeleton has the loaded layout with wide letters", LAYOUT, async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.addInitScript(() => {
    const wide = new CSSStyleSheet();
    wide.replaceSync("dt { letter-spacing: 0.12em }");
    document.adoptedStyleSheets = [wide];
  });
  await signIn(page);
  const got = await skeletonGeometry(page, "/?timeframe=all-time", /\/api\/stats\//, async () => {
    await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
  });
  expect(
    await page
      .locator("dt", { hasText: "Average daily plays" })
      .evaluate((el) => getComputedStyle(el).letterSpacing),
  ).toBe("1.68px");
  expectSameGeometry({
    loading: fixedParts(got.loading, false),
    ready: fixedParts(got.ready, false),
  });
});
