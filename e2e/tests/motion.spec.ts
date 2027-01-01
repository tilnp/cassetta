import { expect, type Page } from "@playwright/test";

import { BUILT_IN } from "../../web/src/theme/builtin.ts";
import { loud } from "./charts";
import { LAYOUT, test } from "./fixtures";
import { settled, shortcuts, signIn, violations } from "./helpers";
import { decodePng } from "./png";
import { loud as loudYear, opened, openYear, year } from "./rewind-year";

// What moves by itself (docs/design.md, Motion): numbers count, the heatmap's squares appear, Rewind's cards and the custom range come in.
// Nobody waits for it here: what is checked is in every frame, or the animation is made so slow that it is still on.

interface Frame {
  address: string;
  texts: string; // the figures as the page has them
  places: string; // where the figures and cards are, without what only the painting moves
  grid: string; // where the heatmap's is, which can come after the figures
  drawn: string[]; // the numbers in between
  outside: string[]; // those that are wider or taller than their place
  canvas: boolean;
}
interface Record {
  frames: Frame[];
  started: string[]; // the names of the stylesheet's animations
  refused: string[]; // by the CSP
}

// record keeps what each frame of the page shows from now on, in every document it opens.
async function record(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.addInitScript(() => {
    const kept: Record = { frames: [], started: [], refused: [] };
    Object.assign(window, { kept });
    document.addEventListener("securitypolicyviolation", (e) =>
      kept.refused.push(e.violatedDirective),
    );
    document.addEventListener("animationstart", (e) => kept.started.push(e.animationName));
    const place = (el: HTMLElement) => {
      let [x, y] = [0, 0];
      for (let e: Element | null = el; e instanceof HTMLElement; e = e.offsetParent) {
        x += e.offsetLeft;
        y += e.offsetTop;
      }
      return [x, y, el.offsetWidth, el.offsetHeight].join();
    };
    const frame = () => {
      const all = [
        ...document.querySelectorAll<HTMLElement>(
          "[data-geometry=stats] dd, [data-figure], [data-card]",
        ),
      ];
      const drawn = [...document.querySelectorAll<HTMLElement>("[data-count]")];
      if (all.length > 0)
        kept.frames.push({
          address: location.pathname,
          texts: all
            .filter((e) => e.matches("dd, [data-figure]"))
            .map((e) => e.textContent)
            .join("|"),
          places: all.map(place).join(" "),
          grid: [...document.querySelectorAll<HTMLElement>("[role=grid]")].map(place).join(),
          drawn: drawn.map((e) => e.dataset["count"] ?? ""),
          outside: drawn
            .filter((e) => {
              const [own, whole] = [e, e.parentElement as HTMLElement].map((e) =>
                e.getBoundingClientRect(),
              ) as [DOMRect, DOMRect];
              return own.width > whole.width + 0.5 || own.height > whole.height + 0.5;
            })
            .map((e) => e.dataset["count"] ?? ""),
          canvas: document.querySelector("canvas") !== null,
        });
      requestAnimationFrame(frame);
    };
    requestAnimationFrame(frame);
  });
  return {
    errors,
    get: () => page.evaluate(() => (window as unknown as { kept: Record }).kept),
    // again forgets what was kept.
    again: () =>
      page.evaluate(() => {
        const { kept } = window as unknown as { kept: Record };
        kept.frames.length = kept.started.length = 0;
      }),
  };
}

// slowly makes the counting and the squares take so long that whatever a test does happens meanwhile, or the counting alone as long as is said.
const slowly = (page: Page, count?: string) =>
  page.addInitScript((count) => {
    const all =
      "--motion-count: 60s; --motion-square: 5s; --motion-square-step: 1s; --motion-square-last: 40s";
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(
      `@media (prefers-reduced-motion: no-preference) { :root { ${count ? `--motion-count: ${count}` : all} } }`,
    );
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  }, count);
// WHOLE is long enough that Rewind's first figure still counts when the last one starts, however few frames a busy computer draws.
const WHOLE = "3s";

const moving = (page: Page) => page.locator("[data-counting], [data-entrance=in], canvas");
const done = (page: Page) => expect(moving(page)).toHaveCount(0);
const canvas = (page: Page) => page.locator("canvas");
const grid = (page: Page) => page.getByRole("grid", { name: /^Plays per day/ });
const numbers = (drawn: string[]) => drawn.map((n) => Number(n.replaceAll(",", "")));

// days answers the heatmap with plays on every day of more than a year, all levels in each week.
async function days(page: Page) {
  await page.route(/\/api\/stats\/heatmap/, (route) => {
    const today = Date.now();
    const list = Array.from({ length: 380 }, (_, i) => ({
      date: new Date(today - (379 - i) * 86_400_000).toISOString().slice(0, 10),
      plays: (i % 5) * 10,
      durationMs: 0,
    }));
    return route.fulfill({
      json: { timeframe: { kind: "last-365-days", first: null, last: null }, days: list },
    });
  });
}

async function openOverview(page: Page) {
  await signIn(page);
  await loud(page);
  await days(page);
  await page.goto("/?timeframe=all-time");
  await expect(page.locator("[data-geometry=stats]")).toContainText("1,234,567");
  await expect(grid(page)).toBeVisible();
}

// grows: every number only goes up in the frames, and never above the last one.
function grows(frames: Frame[], final: number[]) {
  for (const [i, max] of final.entries()) {
    const values = frames.flatMap((f) => (i < f.drawn.length ? [numbers(f.drawn)[i] ?? 0] : []));
    expect(values).toEqual([...values].sort((a, b) => a - b));
    expect(values.at(-1)).toBeLessThanOrEqual(max);
  }
}

for (const [width, height] of [
  [1440, 900],
  [390, 844],
] as const) {
  test.describe(`at ${String(width)} px`, () => {
    test.use({ viewport: { width, height } });

    test(
      "the overview counts and its squares appear, and nothing else changes",
      LAYOUT,
      async ({ page }) => {
        const kept = await record(page);
        await openOverview(page);
        await done(page);
        const { frames, refused } = await kept.get();
        const all = frames.filter((f) => f.texts.includes("1,234,567"));
        const counting = all.filter((f) => f.drawn.length === 8);
        expect(counting.length).toBeGreaterThan(1);
        expect(new Set(all.map((f) => f.texts)).size).toBe(1);
        expect(new Set(all.filter((f) => f.grid !== "").map((f) => f.grid)).size).toBe(1);
        expect(all.some((f) => f.canvas)).toBe(true);
        expect(new Set(all.map((f) => f.places)).size).toBe(1);
        expect(counting.flatMap((f) => f.outside)).toEqual([]);
        grows(counting, [3_456_789, 1_234_567, 345_678, 1235, 234_567, 7300, 123_456, 1234]);
        expect([refused, kept.errors]).toEqual([[], []]);
      },
    );

    test(
      "Rewind's figures count with their cards, and nothing else changes",
      LAYOUT,
      async ({ page }) => {
        await slowly(page, WHOLE);
        const kept = await record(page);
        await openYear(page, loudYear);
        await done(page);
        const { frames, refused } = await kept.get();
        const all = frames.filter((f) => f.texts.includes("1,234,567"));
        const counting = all.filter((f) => f.drawn.length > 0);
        expect(Math.max(...counting.map((f) => f.drawn.length))).toBe(15); // "over 99%" doesn't
        expect(new Set(all.map((f) => f.texts)).size).toBe(1);
        expect(new Set(all.map((f) => f.places)).size).toBe(1);
        expect(counting.flatMap((f) => f.outside)).toEqual([]);
        grows(
          counting.filter((f) => f.drawn.length === 15),
          [1_234_567, 3_456_789],
        );
        expect([refused, kept.errors]).toEqual([[], []]);
      },
    );
  });
}

test("nothing moves with reduced motion or the system's own colors", async ({
  page,
  browserName,
}) => {
  const kept = await record(page);
  const still = async () => {
    await settled(page);
    await settled(page);
    const { frames, started } = await kept.get();
    expect(frames.length).toBeGreaterThan(3);
    expect(frames.filter((f) => f.canvas || f.drawn.length > 0)).toEqual([]);
    expect(started.filter((name) => name !== "pulse")).toEqual([]); // a skeleton's, over at once
  };
  for (const media of [
    { reducedMotion: "reduce", forcedColors: "none" },
    { reducedMotion: "no-preference", forcedColors: "active" },
  ] as const) {
    if (media.forcedColors === "active" && browserName === "webkit") continue; // it has no such setting
    await page.emulateMedia(media);
    await openOverview(page);
    await still();
    await openYear(page);
    if (media.reducedMotion === "reduce") await still();
    else await expect(page.locator("[data-counting]")).toHaveCount(0);
    await page.unrouteAll({ behavior: "wait" });
  }
});

test("it moves once: not with a refresh, the window's focus or a new size", async ({ page }) => {
  const kept = await record(page);
  await openOverview(page);
  await done(page);
  await kept.again();
  await page.route(/\/api\/stats\/totals/, (route) =>
    route.fulfill({
      json: {
        timeframe: { kind: "all-time", first: null, last: null },
        plays: 1_234_999,
        durationMs: 0,
        artists: 1,
        releases: 1,
        tracks: 1,
      },
    }),
  );
  await page.evaluate(() => dispatchEvent(new Event("visibilitychange"))); // the tab is shown again
  await expect(page.locator("[data-geometry=stats]")).toContainText("1,234,999");
  await page.setViewportSize({ width: 800, height: 900 });
  await settled(page);
  const { frames } = await kept.get();
  expect(frames.length).toBeGreaterThan(3);
  expect(frames.filter((f) => f.canvas || f.drawn.length > 0)).toEqual([]);
});

test("another time frame meanwhile leaves the numbers and the squares to it", async ({ page }) => {
  await slowly(page);
  const kept = await record(page);
  await openOverview(page);
  await shortcuts(page);
  await expect.poll(async () => (await kept.get()).frames.at(-1)?.drawn[1]).not.toBe("0");
  const picker = page.getByRole("navigation", { name: "Timeframe" });
  for (const name of ["Year", "Month", "Week"]) {
    await page.keyboard.press("ArrowLeft");
    await expect(picker.getByRole("link", { name })).toHaveAttribute("aria-current", "true");
  }
  await settled(page);
  const { frames } = await kept.get();
  const counting = frames.filter((f) => f.texts.includes("1,234,567"));
  expect(counting.at(-1)?.canvas).toBe(true);
  expect(counting.filter((f) => f.drawn.length !== 8)).toEqual([]);
  grows(counting, [3_456_789, 1_234_567]);
});

test.describe("another period of Rewind meanwhile", () => {
  // Each period has plays of its own.
  const PLAYS = { "2025": 111_111, "2024": 222_222, "2025-12": 333_333, "2025-11": 444_444 };
  async function openPeriods(page: Page) {
    await openYear(page); // its routes; the next one is asked first
    await page.route("**/api/rewind/*", (route) => {
      const address = new URL(route.request().url()).pathname.split("/").at(-1) ?? "";
      const plays = PLAYS[address as keyof typeof PLAYS];
      return route.fulfill({ json: { ...year, main: { ...year.main, plays } } });
    });
    await page.reload();
    await opened(page, "2025");
  }
  const plays = (page: Page) => page.getByRole("region", { name: "In numbers" });

  test("comes in and counts to its own numbers, after 300 ms too", async ({ page }) => {
    await slowly(page, WHOLE);
    const kept = await record(page);
    await page.addInitScript(() => {
      let since = 0;
      const look = (now: number) => {
        if (document.querySelector("[data-counting]")) since ||= now;
        const { kept } = window as unknown as { kept: Record };
        const plays = kept.frames.at(-1)?.drawn[0] ?? "0"; // on its way
        if (since > 0 && now - since >= 300 && plays !== "0")
          document.querySelector<HTMLElement>("nav a[href='/rewind/2024']")?.click();
        else requestAnimationFrame(look);
      };
      if (sessionStorage.getItem("switch")) requestAnimationFrame(look);
    });
    await openPeriods(page);
    await page.evaluate(() => {
      sessionStorage.setItem("switch", "1");
    });
    await page.reload();
    await opened(page, "2024");
    await done(page);
    await expect(plays(page)).toContainText("222,222");
    const { frames, started } = await kept.get();
    const of = (address: string) =>
      frames.filter((f) => f.address === address && f.drawn.length > 0);
    const left = numbers(of("/rewind/2025").at(-1)?.drawn ?? [])[0] ?? 0;
    expect(left).toBeGreaterThan(0);
    expect(left).toBeLessThan(111_111); // it was on its way
    const counting = of("/rewind/2024").filter((f) => f.texts.includes("222,222"));
    expect(counting.length).toBeGreaterThan(1);
    expect(numbers(counting[0]?.drawn ?? [])[0]).toBeLessThan(left);
    grows(
      counting.filter((f) => f.drawn.length === counting[0]?.drawn.length),
      [222_222],
    );
    expect(started.filter((name) => name === "rise-in").length).toBeGreaterThan(24); // both periods' cards
  });

  test("only the last of many quick steps goes on", async ({ page }) => {
    await slowly(page, WHOLE);
    const kept = await record(page);
    await openPeriods(page);
    await shortcuts(page);
    const step = (name: RegExp) =>
      page
        .getByRole("navigation", { name: "Previous and next period" })
        .getByRole("link", { name })
        .click();
    const at = (title: string) =>
      expect(page.getByRole("heading", { level: 1, name: title, exact: true })).toBeVisible();
    await step(/^Previous/);
    await at("2024");
    await step(/^Next/); // loaded already
    await at("2025");
    await page.keyboard.press("Shift+ArrowLeft"); // a year's month
    await at("December 2025");
    await page.keyboard.press("ArrowLeft");
    await at("November 2025");
    await kept.again();
    await page.keyboard.press("Shift+ArrowRight"); // back to the year
    await at("2025");
    await done(page);
    await expect(plays(page)).toContainText("111,111");
    const { frames } = await kept.get();
    const last = frames.filter((f) => f.address === "/rewind/2025" && f.texts.includes("111,111"));
    const counting = last.filter((f) => f.drawn.length > 0);
    expect(Math.max(...counting.map((f) => f.drawn.length))).toBe(16); // its own and no other's
    expect(numbers(counting[0]?.drawn ?? [])[0]).toBeLessThan(111_111 / 2); // from the start
    grows(
      counting.filter((f) => f.drawn.length === 16),
      [111_111],
    );
    expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
    await kept.again();
    await settled(page);
    expect((await kept.get()).frames.filter((f) => f.drawn.length > 0)).toEqual([]);
  });
});

test("everything can be used and read at once", async ({ page }) => {
  await slowly(page);
  await openOverview(page);
  await expect(canvas(page)).toHaveCount(1);

  // The final numbers, for whoever copies, searches or listens.
  const stats = page.locator("[data-geometry=stats]");
  const drawn = (await page.locator("[data-count]").nth(1).getAttribute("data-count")) ?? "";
  expect(Number(drawn.replaceAll(",", ""))).toBeLessThan(1_234_567);
  const copied = await stats.evaluate((el) => {
    getSelection()?.selectAllChildren(el);
    const text = String(getSelection());
    getSelection()?.removeAllRanges();
    return text;
  });
  for (const text of [copied, await stats.innerText(), await stats.ariaSnapshot()]) {
    for (const n of ["3,456,789", "1,234,567", "345,678", "234,567", "123,456"])
      expect(text).toContain(n);
  }
  expect(await violations(page)).toEqual([]);

  // Another unit is there at once, and the others go on.
  await page.getByRole("button", { name: /^Listening time/ }).click();
  await expect(page.locator("[data-counting]")).toHaveCount(7);

  // A pointer passes over the squares; a press or the focus shows them all.
  const day = page.getByRole("gridcell").nth(3);
  await day.hover();
  await expect(page.getByRole("tooltip")).toBeVisible();
  await expect(canvas(page)).toHaveCount(1);
  await page.mouse.down();
  await expect(canvas(page)).toHaveCount(0);
  await page.mouse.up();

  await page.goto("/");
  await expect(canvas(page)).toHaveCount(1);
  await grid(page).focus();
  await expect(canvas(page)).toHaveCount(0);
  await expect(page.getByRole("tooltip")).toBeVisible();
});

test("Rewind has no accessibility violations while it counts", async ({ page }) => {
  await slowly(page);
  await openYear(page);
  await expect(page.locator("[data-entrance=done]")).toBeVisible();
  await expect(page.locator("[data-counting]")).toHaveCount(16);
  expect(await violations(page)).toEqual([]);
});

for (const [width, name] of [
  [1440, "slide-in-beside"],
  [390, "slide-in"],
] as const) {
  test(`the custom range slides in when it is chosen, at ${String(width)} px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const kept = await record(page);
    const slides = async () => (await kept.get()).started.filter((n) => n.startsWith("slide-in"));
    await openOverview(page);
    await page
      .getByRole("navigation", { name: "Timeframe" })
      .getByRole("link", { name: "Custom" })
      .click();
    await page.getByLabel("From", { exact: true }).fill("2023-11-01"); // at once
    await page.getByLabel("To", { exact: true }).fill("2023-11-30");
    await expect.poll(slides).toEqual([name]);
    await expect(page.locator("[data-slide-in]")).toHaveCount(0);
    await page.setViewportSize({ width: width === 390 ? 800 : 700, height: 900 }); // across the width where the fields move to the control's side
    await settled(page);
    expect(await slides()).toEqual([name]);
    await page.getByRole("button", { name: "Apply" }).click();
    await expect(page).toHaveURL(/from=2023-11-01&to=2023-11-30/);
    await settled(page);
    expect(await slides()).toEqual([name]);
    await page.reload();
    await expect(page.getByLabel("From", { exact: true })).toHaveValue("2023-11-01");
    await settled(page);
    expect(await slides()).toEqual([]);
  });
}

test.describe("the heatmap's canvas", () => {
  // pixels reads the canvas: the card's color where nothing is yet, nothing where the page's own squares are seen, and in between each
  // square's color on its way.
  const pixels = (page: Page) =>
    canvas(page).evaluate((el) => {
      const c = (el as HTMLCanvasElement).getContext("2d");
      const card = el.closest("section");
      if (!c || !card) throw new Error("no canvas in a card");
      const rgba = (color: string) => {
        const one = document.createElement("canvas").getContext("2d");
        if (!one) throw new Error("no canvas");
        one.fillStyle = color;
        one.fillRect(0, 0, 1, 1);
        return [...one.getImageData(0, 0, 1, 1).data];
      };
      const { width, height } = el as HTMLCanvasElement;
      const box = el.getBoundingClientRect();
      const unit = height / (7 * 14 + 1); // the canvas is a px more than its 14 px cells

      const cells = [...document.querySelectorAll<HTMLElement>("[role=row]")].map((row) => [
        ...row.querySelectorAll<HTMLElement>("[role=gridcell]"),
      ]);
      const squares = cells.flatMap((row, y) =>
        row.map((cell, x) => ({
          week: x,
          is: [
            ...c.getImageData(
              Math.floor((x * 14 + 7.5) * unit),
              Math.floor((y * 14 + 7.5) * unit),
              1,
              1,
            ).data,
          ],
          own: rgba(getComputedStyle(cell).backgroundColor),
        })),
      );
      return {
        card: rgba(getComputedStyle(card).backgroundColor),
        squares,
        sharp: [width / box.width, height / box.height, devicePixelRatio],
      };
    });

  function expectOnTheWay({ card, squares }: Awaited<ReturnType<typeof pixels>>) {
    const last = Math.max(...squares.map((s) => s.week));
    for (const s of squares.filter((s) => s.week === last)) expect(s.is).toEqual(card);
    const started = squares.filter((s) => s.week === 0);
    for (const { is, own } of started) {
      const way = own.map((v, i) => v - (card[i] ?? 0));
      const most = way.reduce((m, v, i) => (Math.abs(v) > Math.abs(way[m] ?? 0) ? i : m), 0);
      const share = ((is[most] ?? 0) - (card[most] ?? 0)) / (way[most] ?? 1);
      expect(share).toBeGreaterThan(0.1);
      expect(share).toBeLessThanOrEqual(1);
      for (const [i, v] of is.entries())
        expect(Math.abs(v - ((card[i] ?? 0) + share * (way[i] ?? 0)))).toBeLessThanOrEqual(3);
    }
  }

  for (const { id } of BUILT_IN)
    test(`has the colors of the theme ${id}`, async ({ page }) => {
      await slowly(page);
      await page.addInitScript((id) => {
        localStorage.setItem("cassetta.theme", id);
      }, id);
      await days(page);
      await page.goto("/"); // as a guest
      await expect(canvas(page)).toHaveCount(1);
      // Until the first week's squares can be told from the card.
      await page.waitForFunction(() => {
        const el = document.querySelector("canvas");
        const c = el?.getContext("2d");
        if (!el || !c) return false;
        const at = (x: number, y: number) => c.getImageData(x, y, 1, 1).data;
        const card = at(el.width - 2, 1);
        const cell = el.height / 7;
        return [0, 1, 2, 3, 4, 5, 6].some((day) =>
          at(Math.floor(cell / 2), Math.floor((day + 0.5) * cell)).some(
            (v, i) => Math.abs(v - (card[i] ?? 0)) > 40,
          ),
        );
      });
      expectOnTheWay(await pixels(page));
    });

  for (const [width, ratio] of [
    [1440, 1],
    [390, 3],
    [2560, 1.5], // a large screen, zoomed: nothing falls on whole pixels
    [1152, 1.25],
  ] as const) {
    test.describe(`at ${String(width)} px and ${String(ratio)} pixels a px`, () => {
      test.use({ viewport: { width, height: 1000 }, deviceScaleFactor: ratio });

      test("is as sharp as the screen, hides all of the grid and leaves it as it is", async ({
        page,
      }) => {
        await slowly(page);
        await openOverview(page);
        await expect(canvas(page)).toHaveCount(1);
        const { sharp } = await pixels(page);
        const [x = 0, y = 0] = sharp;
        expect(Math.abs(x / ratio - 1)).toBeLessThan(0.01);
        expect(Math.abs(y / ratio - 1)).toBeLessThan(0.01);

        // The half that comes last has one color, up to the grid's edges and beyond.
        const box = await grid(page).boundingBox();
        if (!box) throw new Error("no grid");
        const half = {
          x: Math.round(box.x + box.width * 0.6),
          y: Math.floor(box.y) - 3,
          width: Math.round(box.width * 0.4) + 4,
          height: Math.ceil(box.height) + 6,
        };
        const { data } = decodePng(await page.screenshot({ clip: half }));
        const colors = new Set<string>();
        for (let i = 0; i < data.length; i += 4) colors.add(data.subarray(i, i + 3).join());
        expect(colors.size).toBe(1);

        // Once it is over: what a page without motion shows.
        await grid(page).focus();
        await grid(page).blur();
        await expect(canvas(page)).toHaveCount(0);
        const after = await grid(page).screenshot();
        await page.emulateMedia({ reducedMotion: "reduce" });
        await page.reload();
        await expect(grid(page)).toBeVisible();
        expect(after.equals(await grid(page).screenshot())).toBe(true);
      });
    });
  }

  test("gives way to a new size and another theme, and ends with the page", async ({ page }) => {
    const kept = await record(page);
    await slowly(page);
    await openOverview(page);
    await expect(canvas(page)).toHaveCount(1);
    await page.setViewportSize({ width: 800, height: 900 });
    await expect(canvas(page)).toHaveCount(0);

    await page.emulateMedia({ colorScheme: "light" });
    await page.reload();
    await expect(canvas(page)).toHaveCount(1);
    await page.emulateMedia({ colorScheme: "dark" });
    await expect(canvas(page)).toHaveCount(0);

    await page.reload();
    await expect(canvas(page)).toHaveCount(1);
    const main = page.getByRole("navigation", { name: "Main" });
    await main.getByRole("link", { name: "About" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "About" })).toBeVisible();
    await expect(moving(page)).toHaveCount(0);
    await main.getByRole("link", { name: "Home" }).click();
    await expect(canvas(page)).toHaveCount(1); // opened anew
    expect(kept.errors).toEqual([]);
  });

  test("isn't needed: without one the squares are there at once", async ({ page }) => {
    const kept = await record(page);
    await page.addInitScript(() => {
      HTMLCanvasElement.prototype.getContext = () => null;
    });
    await openOverview(page);
    await expect(grid(page)).toBeVisible();
    await expect(canvas(page)).toHaveCount(0);
    expect((await kept.get()).frames.filter((f) => f.canvas)).toEqual([]);
    expect(kept.errors).toEqual([]);
  });
});
