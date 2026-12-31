import { expect, type Page } from "@playwright/test";

import type { components } from "../../web/src/api/schema";
import { CARDS, pack, SIZES, type CardId } from "../../web/src/features/rewind/pack.ts";
import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import {
  expectAccessible,
  expectSameGeometry,
  geometry,
  settled,
  shortcuts,
  signIn,
  skeletonGeometry,
} from "./helpers";
import { loud, periods, year } from "./rewind-year";

type Schemas = components["schemas"];

// Rewind (docs/design.md, ADR-0033/0034). The imported export has 3 listens of "E2E Artist" on Tuesday 14 November 2023, so 2023,
// November 2023 and week 46 have cards.

async function opened(page: Page, title: string) {
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
  await expect(page.locator("[data-entrance]")).toBeVisible();
}

// entrances are the names of the cards' animations.
const entrances = (page: Page) =>
  page
    .locator("[data-entrance] > *")
    .evaluateAll((cards) => cards.map((card) => getComputedStyle(card).animationName));

const PICTURE = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
  "base64",
);

// openYear opens the made-up 2025 with every card (rewind-year.ts) as the admin, or another answer in its place.
async function openYear(page: Page, answer = year) {
  await signIn(page);
  await page.route("**/api/rewind", (route) => route.fulfill({ json: periods }));
  await page.route("**/api/rewind/*", (route) => route.fulfill({ json: answer }));
  // On the year's last day, so its December isn't over: the longest a chart's labels get.
  await page.route("**/api/viewer", async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      response,
      json: { ...((await response.json()) as object), today: "2025-12-31" },
    });
  });
  await page.route("**/api/art/**", (route) =>
    route.fulfill({ contentType: "image/png", body: PICTURE }),
  );
  await page.goto("/rewind/2025");
  await opened(page, "2025");
  if (answer.breakdown)
    await expect(page.getByRole("option", { name: /2025 so far/ })).toBeAttached();
}

// only is an answer with some of its cards.
const only = (answer: Schemas["Rewind"], cards: readonly string[]) =>
  Object.fromEntries(
    Object.entries(answer).filter(([k]) => k === "period" || cards.includes(k)),
  ) as Schemas["Rewind"];

const sideways = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

const kind = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Kind of period" }).getByRole("link", { name });

test("the admin finds a year, a month and a week with listens", async ({ page }) => {
  await signIn(page);
  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Rewind" })
    .click();
  await expect(page).toHaveURL(/\/rewind\/\d{4}$/); // the newest year that is open has no listens
  await page.getByRole("main").getByRole("link", { name: "2023", exact: true }).click();
  await opened(page, "2023");
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
  await expect(page.getByRole("region", { name: "Top tracks" })).toContainText("Song 1");

  await kind(page, "Month").click();
  await expect(page.getByRole("heading", { name: "No listens in December 2023" })).toBeVisible();
  await shortcuts(page);
  await page.keyboard.press("ArrowLeft");
  await opened(page, "November 2023");
  await expect(page).toHaveURL("/rewind/2023-11");

  await page.getByRole("button", { name: "November 2023" }).press("Enter"); // the picker
  const months = page.getByRole("dialog", { name: "Choose a month" });
  await expect(months.getByRole("link", { name: "November 2023" })).toBeFocused();
  await page.keyboard.press("ArrowRight"); // the picker's key, not the page's
  await expect(months.getByRole("link", { name: "December 2023, no listens" })).toBeFocused();
  await expect(page).toHaveURL("/rewind/2023-11");
  await page.keyboard.press("Escape");
  await expect(months).toHaveCount(0);

  await page.goto("/rewind/2023-W46");
  await opened(page, "Week 46, 2023");
  await expect(page.getByText("13 – 19 Nov")).toBeVisible();
  await kind(page, "Year").click();
  await opened(page, "2023");
  await page.goBack();
  await opened(page, "Week 46, 2023");
});

test("the picker stays open for a press inside it, and opens a month with the mouse", async ({
  page,
}) => {
  await signIn(page);
  await page.goto("/rewind/2023-11");
  await opened(page, "November 2023");
  await page.getByRole("button", { name: "November 2023" }).click();
  const months = page.getByRole("dialog", { name: "Choose a month" });
  // Before the first listen: can't be opened. Playwright wouldn't press what is disabled; a mouse does.
  await months.getByText("Jan", { exact: true }).click({ force: true });
  await expect(months).toBeVisible();
  await months.click({ position: { x: 3, y: 3 } }); // the panel's padding
  await expect(months).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(months).toHaveCount(0);
  await page.getByRole("button", { name: "November 2023" }).click();
  await months.getByRole("button", { name: "Next year" }).click();
  await months.getByRole("link", { name: /^March 2024/ }).click();
  await expect(page).toHaveURL("/rewind/2024-03");
  await expect(months).toHaveCount(0);
});

test("a guest is refused the kinds that are off, and what is too far back", async ({ page }) => {
  for (const address of ["2023-W46", "all", "2010"]) {
    await page.goto(`/rewind/${address}`);
    await expect(page.getByRole("heading", { name: "This Rewind isn't available" })).toBeVisible();
    expect((await page.request.get(`/api/rewind/${address}`)).status()).toBe(403);
  }
  await expect(kind(page, "Week")).toHaveCount(0);
  await expect(kind(page, "Month")).toBeVisible();
});

// The server answers by what the guest may open, whether or not anything was heard (ADR-0034); the page doesn't offer such a year.
test("a guest doesn't get a year before the first listen", async ({ page }) => {
  const get = async (path: string) => (await page.request.get(path)).json() as Promise<unknown>;
  const { kinds } = (await get("/api/rewind")) as typeof periods;
  const { rewind } = (await get("/api/viewer")) as Schemas["Viewer"];
  const before = String(Number(kinds.find((k) => k.kind === "year")?.from) - 1);
  const reach = rewind.find((k) => k.kind === "year")?.from ?? "";
  const answer = await page.request.get(`/api/rewind/${before}`);
  expect(answer.status()).toBe(before >= reach ? 200 : 403); // too far back once 2028 is over
  if (answer.ok()) expect(((await answer.json()) as typeof year).main.plays).toBe(0);
  await page.goto(`/rewind/${before}`);
  await expect(page.getByRole("heading", { name: "This Rewind isn't available" })).toBeVisible();
});

test("a period that isn't over says when it opens", async ({ page }) => {
  await signIn(page);
  const { kinds } = (await (await page.request.get("/api/rewind")).json()) as typeof periods;
  const upcoming = kinds.find((k) => k.kind === "week")?.upcoming;
  expect(upcoming).toBeTruthy();
  await page.goto(`/rewind/${upcoming?.address ?? ""}`);
  await expect(
    page.getByRole("heading", { name: /^This week's Rewind is available on Monday, / }),
  ).toBeVisible();
  await expect(page.locator("[data-entrance]")).toHaveCount(0);
});

test("the steps keep the focus at an end, and on the way back", async ({ page }) => {
  await openYear(page);
  const steps = page.getByRole("navigation", { name: "Previous and next period" });
  await steps.getByRole("link", { name: "Previous: 2024" }).press("Enter");
  await expect(page).toHaveURL("/rewind/2024");
  const previous = steps.getByRole("link", { name: /^Previous/ });
  await expect(previous).toHaveAttribute("aria-disabled", "true");
  await expect(previous).toBeFocused();
  await shortcuts(page);
  await page.keyboard.press("ArrowRight");
  await expect(page).toHaveURL("/rewind/2025");
  await expect(previous).toHaveAttribute("href", "/rewind/2024");
  await expect(previous).toBeFocused();
});

test("the arrow keys belong to a chart that has the focus", async ({ page }) => {
  await openYear(page);
  await shortcuts(page);
  await page.getByRole("listbox").first().focus();
  await page.keyboard.press("ArrowLeft");
  await expect(page).toHaveURL("/rewind/2025");
  await page.getByRole("listbox").first().blur();
  await page.keyboard.press("ArrowLeft");
  await expect(page).toHaveURL("/rewind/2024");
});

// layoutOf is what the collage's grid is like, and what is wrong with its cards: one on another, words that are cut, covers that touch.
const layoutOf = (page: Page) =>
  page.locator("[data-entrance]").evaluate((grid) => {
    const box = grid.getBoundingClientRect();
    const style = getComputedStyle(grid);
    const tracks = style.gridTemplateColumns.split(" ").length;
    const gap = parseFloat(style.columnGap);
    const row = parseFloat(style.gridAutoRows);
    const column = (box.width - gap * (tracks - 1)) / tracks;
    const taken = new Map<string, string>();
    const problems: string[] = [];
    for (const tile of grid.children) {
      const id = tile.getAttribute("data-card") ?? "?";
      const r = tile.getBoundingClientRect();
      const at = (v: number, size: number) => Math.round(v / (size + gap));
      for (let x = at(r.left - box.left, column); x < at(r.right - box.left + gap, column); x++)
        for (let y = at(r.top - box.top, row); y < at(r.bottom - box.top + gap, row); y++) {
          const cell = `${String(x)},${String(y)}`;
          if (taken.has(cell)) problems.push(`${id} is on ${taken.get(cell) ?? ""}`);
          taken.set(cell, id);
        }
      // What a card cuts off, but for a name's own ellipsis, clamped lines and what scrolls.
      const card = tile.firstElementChild;
      if (!card) continue;
      const inside = card.getBoundingClientRect();
      for (const el of card.querySelectorAll("*")) {
        if (el.closest(".sr-only, svg")) continue;
        if (![...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim()))
          continue;
        // What is shortened is whole in its title, which a desktop shows (docs/design.md, Long names); a date never is.
        const line = el.closest<HTMLElement>(".truncate, [class*=line-clamp]");
        if (
          line &&
          (line.scrollWidth > line.clientWidth || line.scrollHeight > line.clientHeight + 1)
        ) {
          const said = (line.textContent ?? "").slice(0, 40);
          if (!line.closest("[title]")) problems.push(`${id}: "${said}" has no title`);
          if (line.closest("[data-whole]")) problems.push(`${id}: "${said}" is cut`);
        }
        const around: CSSStyleDeclaration[] = [];
        for (let a: Element | null = el; a && a !== card; a = a.parentElement)
          around.push(getComputedStyle(a));
        if (around.some((c) => c.overflowY === "auto")) continue;
        const shortened = around.some(
          (c) => c.textOverflow === "ellipsis" || !["none", ""].includes(c.webkitLineClamp),
        );
        // A name in a list keeps room to be told by.
        if (id.startsWith("top") && el.matches("li [title]") && el.clientWidth < 80)
          problems.push(`${id}: ${String(el.clientWidth)} px for "${el.textContent ?? ""}"`);
        // Names may be shortened, a card's figure never.
        if (el.hasAttribute("data-figure") && el.scrollWidth > el.clientWidth)
          problems.push(`${id}: the figure "${el.textContent ?? ""}" is shortened`);
        const e = el.getBoundingClientRect();
        if (e.bottom > inside.bottom + 0.5 || (!shortened && e.right > inside.right + 0.5))
          problems.push(`${id}: "${(el.textContent ?? "").slice(0, 40)}" is cut`);
      }
    }
    const covers = [...grid.querySelectorAll("[data-card=loyal] li")].map((li) => {
      const r = (li.firstElementChild ?? li).getBoundingClientRect();
      return [r.left, r.right] as const;
    });
    covers.forEach(([left], i) => {
      const before = covers[i - 1]?.[1] ?? -Infinity;
      if (left - before < 11) problems.push(`loyal: ${String(left - before)} px between covers`);
    });
    const rows = Math.round((box.height + gap) / (row + gap));
    return {
      columns: tracks,
      cards: grid.children.length,
      holes: tracks * rows - taken.size,
      problems,
    };
  });

// docs/design.md (Rewind): 4 columns from 56 rem of content, 2 on tablets and phones, 1 below about 340 px; no holes, nothing cut.
for (const [width, height, columns] of [
  [1920, 1080, 4],
  [1280, 800, 4],
  [1024, 768, 4],
  [768, 1024, 2],
  [390, 844, 2],
  [360, 800, 2],
  [320, 640, 1],
] as const) {
  test.describe(`every card at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    for (const [answer, what] of [
      [year, "what it says"],
      [loud, "the largest number"],
    ] as const) {
      test(`has its place, and ${what} fits it`, LAYOUT, async ({ page }) => {
        await page.emulateMedia({ reducedMotion: "reduce" });
        await openYear(page, answer);
        expect(await sideways(page)).toBeLessThanOrEqual(0);
        expect(await layoutOf(page)).toEqual({ columns, cards: 24, holes: 0, problems: [] });
        expect(await cutOff(page.getByRole("main"))).toEqual([]);
      });
    }

    test("passes axe", async ({ page }) => {
      await openYear(page);
      await expectAccessible(page);
    });

    // On its own: expectAccessible gives the color scheme back at its end, and the colors take a moment to follow.
    test("passes axe with the picker open", async ({ page }) => {
      await openYear(page);
      await page.getByRole("button", { name: "2025" }).click();
      await expect(page.getByRole("dialog", { name: "Choose a year" })).toBeVisible();
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await expectAccessible(page);
    });
  });
}

// The narrowest cards there are, one of four columns just above 56 rem, in sets of cards that give them that size (pack), with the
// longest dates a guest gets.
test.describe("in the smallest cards", () => {
  test.use({ viewport: { width: 1024, height: 768 } });

  const date = "2025-09";
  const guests = {
    ...year,
    artistMilestones: (year.artistMilestones ?? []).map((m) => ({ ...m, date })),
    releaseMilestones: (year.releaseMilestones ?? []).map((m) => ({ ...m, date })),
    trackMilestones: (year.trackMilestones ?? []).map((m) => ({ ...m, date })),
    milestones: {
      plays: [{ plays: 100_000, date, track: null }],
      minutes: [{ minutes: 1_000_000, date }],
    },
  };
  for (const [id, beside] of [
    ["artistMilestones", "session"],
    ["releaseMilestones", "duo"],
    ["trackMilestones", "releaseMilestones"],
    ["milestones", "releaseMilestones"],
    ["topDays", "duo"],
  ] as const) {
    test(`dates and figures are whole: ${id}`, LAYOUT, async ({ page }) => {
      await openYear(page, only(guests, ["main", "breakdown", id, beside]));
      expect((await page.locator(`[data-card=${id}]`).boundingBox())?.width).toBeLessThan(260);
      expect((await layoutOf(page)).problems).toEqual([]);
    });
  }
});

// Each card at one column's width, where a column is narrowest: four of them just above 56 rem, two just above 340 px, beside
// whichever cards make pack give it that size. It never gives it to a top list.
for (const [width, height, columns] of [
  [1024, 768, 4],
  [344, 882, 2],
] as const) {
  test.describe(`alone in a column at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    for (const id of CARDS) {
      if (!SIZES[id][columns].some(([w, h]) => w === 1 && h === 1)) continue;
      if (id === "topArtists" || id === "topReleases" || id === "topTracks") continue;
      test(`${id} says all it has to`, LAYOUT, async ({ page }) => {
        await page.emulateMedia({ reducedMotion: "reduce" });
        const small = (cards: CardId[]) =>
          pack(cards, columns).some((t) => t.id === id && t.width === 1 && t.height === 1);
        const shown = CARDS.flatMap((a) => CARDS.map((b): CardId[] => ["main", id, a, b])).find(
          (cards) => new Set(cards).size === 4 && small(cards),
        );
        for (const answer of [year, loud]) {
          await openYear(page, only(answer, shown ?? []));
          const card = page.locator(`[data-card=${id}]`);
          expect((await card.boundingBox())?.width).toBeLessThan(width / columns);
          expect(await cutOff(card)).toEqual([]);
        }
      });
    }
  });
}

// The admin can switch off all cards but the main one (ADR-0033): alone, or with one other, it fills its rows, and what it says fits.
for (const [width, height] of [
  [1280, 800],
  [390, 844],
  [320, 640],
] as const) {
  test.describe(`very few cards at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    const others = [undefined, ...CARDS.filter((id) => id !== "main")];
    for (let from = 0; from < others.length; from += 6) {
      const some = others.slice(from, from + 6);
      test(
        `the main card with ${some.map((id) => id ?? "nothing").join(" or ")}`,
        LAYOUT,
        async ({ page }) => {
          await page.emulateMedia({ reducedMotion: "reduce" });
          const problems: Record<string, unknown> = {};
          for (const id of some) {
            const cards = id ? ["main", id] : ["main"];
            await openYear(page, only(loud, cards));
            const layout = await layoutOf(page);
            const cut = await cutOff(page.getByRole("main"));
            if (
              layout.cards !== cards.length ||
              layout.holes ||
              layout.problems.length ||
              cut.length
            )
              problems[cards.join()] = { ...layout, cut };
          }
          expect(problems).toEqual({});
        },
      );
    }
  });
}

// A card's parts have more or less room at every width, and what is beside what changes: what fits at the widths above may not fit
// between them.
for (const [from, to] of [
  [320, 700],
  [704, 1100],
  [1104, 1500],
  [1504, 1920],
] as const) {
  test(
    `the largest numbers fit at every width from ${String(from)} to ${String(to)} px`,
    LAYOUT,
    async ({ page }) => {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await openYear(page, loud);
      const problems: Record<string, string[]> = {};
      for (let width = from; width <= to; width += 16) {
        await page.setViewportSize({ width, height: 900 });
        await settled(page);
        const found = await cutOff(page.locator("[data-entrance]"));
        if (found.length > 0) problems[width] = found;
      }
      expect(problems).toEqual({});
    },
  );
}

test(
  "a name with nothing under it is level with its cover and its plays",
  LAYOUT,
  async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await openYear(page);
    const off = await page.locator("[data-card=topArtists] li").evaluateAll((rows) =>
      rows.map((row) => {
        const middle = (el: Element | null | undefined) => {
          const r = el?.getBoundingClientRect();
          return r ? r.top + r.height / 2 : NaN;
        };
        const name = row.querySelector("[title]");
        const at = middle(name);
        return Math.max(
          Math.abs(at - middle(row.firstElementChild)),
          Math.abs(at - middle(name?.parentElement?.lastElementChild)),
        );
      }),
    );
    expect(off).toHaveLength(4);
    expect(Math.max(...off)).toBeLessThanOrEqual(1);
  },
);

const twelveYears: Schemas["RewindBreakdown"] = {
  by: "year",
  bars: Array.from({ length: 12 }, (_, i) => ({
    of: String(2014 + i),
    plays: 1000 * (i + 1),
    durationMs: 0,
    track: null,
  })),
};

// On its own, and last: no script runs on the page after getByRole("region") (docs/testing.md).
test("the chart of the years is a region with its name", async ({ page }) => {
  await openYear(page, { ...year, breakdown: twelveYears });
  await expect(page.getByRole("region", { name: "Plays by year" })).toBeVisible();
});

for (const [width, height] of [
  [390, 844],
  [360, 800],
  [320, 640],
] as const) {
  test.describe(`twelve years at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    test("have names that don't touch", LAYOUT, async ({ page }) => {
      await openYear(page, { ...year, breakdown: twelveYears });
      const ticks = page.locator("[data-card=breakdown] [data-ticks] > * > :first-child");
      const names = await ticks.evaluateAll((all) =>
        all.flatMap((t) => {
          const range = document.createRange();
          range.selectNodeContents(t);
          const { left, right, width } = range.getBoundingClientRect();
          return width > 0 ? [[left, right] as const] : [];
        }),
      );
      expect(names.length).toBeGreaterThanOrEqual(6);
      const gaps = names.slice(1).map(([left], i) => left - (names[i]?.[1] ?? 0));
      expect(Math.min(...gaps)).toBeGreaterThanOrEqual(4);
    });
  });
}

test.describe("on the narrowest phone", () => {
  test.use({ viewport: { width: 320, height: 640 } });

  test(
    "the longest title takes one line, so the header is as tall for every period",
    LAYOUT,
    async ({ page }) => {
      await signIn(page);
      const heights: (number | undefined)[] = [];
      for (const [address, title] of [
        ["2023", "2023"],
        ["2023-09", "September 2023"],
        ["2023-W46", "Week 46, 2023"],
      ] as const) {
        await page.goto(`/rewind/${address}`);
        await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
        await expect(kind(page, "Year")).toBeVisible();
        heights.push((await geometry(page))["rewind-header"]?.height);
      }
      expect(new Set(heights).size).toBe(1);
    },
  );
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the header stays at the top while the page scrolls", async ({ page }) => {
    await openYear(page);
    await page.evaluate(() => {
      window.scrollTo(0, 1500);
    });
    await expect.poll(async () => (await geometry(page))["rewind-header"]?.y).toBe(0);
    await page.getByRole("link", { name: "Previous: 2024" }).click();
    await expect(page).toHaveURL("/rewind/2024");
  });
});

for (const [width, height] of [
  [1440, 900],
  [768, 1024],
  [390, 844],
  [320, 640],
] as const) {
  test.describe(`the skeleton at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    test("has the loaded layout", LAYOUT, async ({ page }) => {
      await signIn(page);
      await page.emulateMedia({ reducedMotion: "reduce" });
      const got = await skeletonGeometry(page, "/rewind/2023", /\/api\/rewind(\/.*)?$/, () =>
        opened(page, "2023"),
      );
      expectSameGeometry(got);
    });
  });
}

test.describe("the heatmap's days", () => {
  // A day four weeks ago: its week is over, whatever today is.
  const day = (page: Page) =>
    page
      .getByRole("grid", { name: /^Plays per day/ })
      .getByRole("row")
      .first()
      .getByRole("gridcell")
      .nth(-5);

  test("open their week with a click", async ({ page }) => {
    await signIn(page);
    await page.goto("/");
    await expect(day(page)).toHaveAccessibleDescription(/^Opens Week \d+, \d{4}$/);
    await day(page).click();
    await expect(page).toHaveURL(/\/rewind\/\d{4}-W\d{2}$/);
  });

  test("open the running week's page, which says when it is available", async ({ page }) => {
    await signIn(page);
    await page.goto("/");
    const monday = page
      .getByRole("grid", { name: /^Plays per day/ })
      .getByRole("row")
      .first()
      .getByRole("gridcell")
      .last(); // this week's Monday
    await expect(monday).toHaveAccessibleDescription(/^Opens Week/);
    await monday.click();
    await expect(
      page.getByRole("heading", { name: /^This week's Rewind is available on Monday, / }),
    ).toBeVisible();
  });

  test.describe("on a touch screen", () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

    test("show their tooltip first, and open with a second tap", async ({ page }) => {
      await signIn(page);
      await page.goto("/");
      await expect(day(page)).toHaveAccessibleDescription(/^Opens Week/);
      await day(page).tap();
      await expect(page.getByRole("tooltip")).toBeVisible();
      await expect(page).toHaveURL("/");
      await day(page).tap();
      await expect(page).toHaveURL(/\/rewind\/\d{4}-W\d{2}$/);
    });

    test("are explained by a button, whose text stays for a tap on it", async ({ page }) => {
      await signIn(page);
      await page.goto("/");
      await page.getByRole("button", { name: "About the days" }).tap();
      const text = page.getByText(/^Click a day to open its week in Rewind/);
      await text.tap();
      await expect(text).toBeVisible();
      await page.getByRole("heading", { name: "Activity" }).tap();
      await expect(text).toHaveCount(0);
    });
  });
});

for (const [width, height] of [
  [1920, 1080],
  [320, 640],
] as const) {
  test.describe(`the heatmap's info button at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    test("the text fits the window", LAYOUT, async ({ page }) => {
      await signIn(page);
      await page.goto("/");
      await page.getByRole("button", { name: "About the days" }).click();
      const text = page.getByText(/^Click a day to open its week in Rewind/);
      await expect(text).toBeVisible();
      const box = await text.boundingBox();
      expect(box?.x).toBeGreaterThanOrEqual(0);
      expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(width);
      expect(box?.height).toBeLessThanOrEqual(120);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
    });

    test("says what a day opens: click, mouse, keyboard", async ({ page }) => {
      await signIn(page);
      await page.goto("/");
      const button = page.getByRole("button", { name: "About the days" });
      const text = page.getByText(/^Click a day to open its week in Rewind/);
      await button.click();
      await expect(text).toBeVisible();
      await expectAccessible(page);
      await page.keyboard.press("Escape");
      await expect(text).toHaveCount(0);

      await page.mouse.move(0, 0);
      await button.hover();
      await expect(text).toBeVisible();
      await text.hover(); // it stays while the mouse is on what it says
      await expect(text).toBeVisible();
      await page.mouse.move(0, 0);
      await expect(text).toHaveCount(0);

      await button.focus();
      await page.keyboard.press("Enter");
      await expect(text).toBeVisible();
      await page.getByRole("grid", { name: /^Plays per day/ }).focus();
      await expect(text).toHaveCount(0);
    });
  });
}

test("the cards come in one after another, once, and at once under reduced motion", async ({
  page,
}) => {
  // Every card's entrance as it starts, after its delay: read from the page at one moment, an early one may be over.
  await page.addInitScript(() => {
    const started: { name: string; delay: string }[] = [];
    Object.assign(window, { started });
    document.addEventListener("animationstart", (e) => {
      if (!(e.target as Element).matches("[data-entrance] > *")) return;
      const { animationDelay, animationDuration } = getComputedStyle(e.target as Element);
      started.push({ name: e.animationName, delay: `${animationDelay} ${animationDuration}` });
    });
  });
  const started = () =>
    page.evaluate(
      () => (window as unknown as { started: { name: string; delay: string }[] }).started,
    );
  await signIn(page);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await openYear(page);
  await expect(page.locator("[data-entrance=done]")).toBeVisible();
  const cards = await started();
  expect(cards).toHaveLength(24);
  expect(cards.slice(0, 3)).toEqual([
    { name: "rise-in", delay: "0s 0.18s" },
    { name: "rise-in", delay: "0.03s 0.18s" },
    { name: "rise-in", delay: "0.06s 0.18s" },
  ]);

  await page.setViewportSize({ width: 800, height: 900 }); // two columns: some cards change places
  await expect(page.locator("[data-collage='2']")).toBeVisible();
  const waiting = () =>
    page.evaluate(
      () =>
        document.getAnimations().filter((a) => (a as CSSAnimation).animationName === "rise-in")
          .length,
    );
  expect(await waiting()).toBe(0); // one that starts again waits for its delay first
  expect(await started()).toHaveLength(24);

  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.reload();
  await opened(page, "2025");
  expect(new Set(await entrances(page))).toEqual(new Set(["none"]));
  expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
});
