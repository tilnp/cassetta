import { expect, type Page } from "@playwright/test";

import { artistsOf } from "./charts";
import { test } from "./fixtures";
import { dialog, helpOpened } from "./help";
import { expectAccessible, settled, signIn } from "./helpers";
import {
  body,
  bodyAt,
  bodyScroll,
  clickOpener,
  DESKTOP,
  fakeCharts,
  lengthen,
  LONG,
  opener,
  openPage,
  openScrolled,
  OTHERS,
  PHONE,
  RESTORE,
  scrollY,
  SHORT,
  still,
  TOP_ARTISTS,
  wheelAt,
} from "./modal";
import { decodePng } from "./png";

// docs/design.md (Modals), #153: while a modal is open only the modal scrolls, and the page behind keeps its position.

// middle is the middle of the modal's header or scrolling part.
async function middle(page: Page, part: "header" | "body"): Promise<[number, number]> {
  const of = part === "body" ? body(page) : dialog(page).getByRole("heading").first();
  const box = await of.boundingBox();
  if (!box) throw new Error("no box");
  return [box.x + box.width / 2, box.y + box.height / 2];
}

// expectScrolls says that the page scrolls again.
async function expectScrolls(page: Page, by = 300) {
  const y = await scrollY(page);
  await wheelAt(page, 200, 300, by);
  await expect.poll(() => scrollY(page)).not.toBe(y);
}

for (const [size, viewport] of [
  ["desktop", DESKTOP],
  ["phone", PHONE],
] as const) {
  test.describe(size, () => {
    test.use({ viewport });

    for (const [length, modal] of [
      ["long", LONG],
      ["short", SHORT],
    ] as const) {
      test(`the wheel never moves the page behind a ${length} modal`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const { end } = await bodyScroll(page);
        if (length === "long") expect(end).toBeGreaterThan(50);
        else expect(end).toBe(0);
        // The scrollbar takes up no space here, as on phones and most Macs, so none is kept free.
        expect(
          await page.evaluate(() => getComputedStyle(document.documentElement).paddingRight),
        ).toBe("0px");
        for (const by of [300, -300]) {
          await wheelAt(page, 5, 5, by); // the scrim
          expect(await still(page), `the scrim, ${String(by)}`).toBe(y);
          await wheelAt(page, ...(await middle(page, "header")), by);
          expect(await still(page), `the header, ${String(by)}`).toBe(y);
        }
        const [x, inside] = await middle(page, "body");
        // On past both ends: the first turn reaches the end, the next ones have nothing left to scroll.
        for (const by of [3000, 300, 300, -3000, -300, -300]) {
          await wheelAt(page, x, inside, by);
          await expect.poll(() => bodyAt(page)).toBe(by > 0 && end > 0 ? "end" : "top");
          expect(await still(page), `the body, ${String(by)}`).toBe(y);
        }
      });

      test(`no key moves the page behind a ${length} modal`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const keys = ["PageDown", "ArrowDown", "End", "PageUp", "ArrowUp", "Home"];
        for (const key of keys) {
          await page.keyboard.press(key);
          expect(await still(page), `${key} on Close`).toBe(y);
        }
        // With the focus on no control, Space scrolls too.
        await dialog(page).getByRole("heading").first().click();
        for (const key of ["Space", "Shift+Space", ...keys]) {
          await page.keyboard.press(key);
          expect(await still(page), key).toBe(y);
        }
        await expect(dialog(page)).toBeVisible();
      });
    }

    for (const modal of OTHERS) {
      test(`${modal.name}, from ${modal.path}: the page stays`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const [x, inside] = await middle(page, "body");
        await wheelAt(page, x, inside, 5000);
        await still(page);
        await wheelAt(page, x, inside, 500); // the body is at its end
        expect(await still(page), "wheel").toBe(y);
        await page.keyboard.press("End");
        expect(await still(page), "End").toBe(y);
      });
    }

    // The opener is partly above the window, so giving it the focus back would scroll to it.
    const CUT = -8;

    for (const modal of [LONG, RESTORE, TOP_ARTISTS]) {
      test(`${modal.name}: the page is where it was after closing`, async ({ page }) => {
        const y = await openScrolled(page, modal, CUT);
        const ways: Record<string, () => Promise<void>> = {};
        ways["Esc"] = () => page.keyboard.press("Escape");
        ways["Close"] = () => dialog(page).getByRole("button", { name: "Close" }).click();
        // On a phone the top 25 fills the screen: there is no scrim to click.
        if (!(size === "phone" && modal === TOP_ARTISTS))
          ways["the scrim"] = () => page.mouse.click(5, 5);
        if (modal === TOP_ARTISTS)
          ways["back"] = async () => {
            await page.goBack();
          };
        for (const [way, close] of Object.entries(ways)) {
          if ((await dialog(page).count()) === 0) await clickOpener(page, modal);
          await close();
          await expect(dialog(page), way).toHaveCount(0);
          await expect(opener(page, modal), way).toBeFocused();
          expect(await still(page), way).toBe(y);
        }
        await expectScrolls(page);
      });
    }

    // The one closing after which the page may move: the restore's progress takes the focus, and must be seen.
    test("a restore that starts shows its progress", async ({ page }) => {
      await page.route(/\/api\/restore(\?|$)/, async (route) => {
        const running = {
          status: "running",
          startedAt: "2026-01-02T03:04:05Z",
          finishedAt: null,
          backupTime: "2026-01-01T00:00:00Z",
          listens: 10,
          total: 100,
          error: null,
        };
        if (route.request().method() === "POST") {
          await route.fulfill({ status: 202, json: running });
        } else await route.continue();
      });
      await openScrolled(page, RESTORE, viewport.height - (size === "phone" ? 100 : 50));
      const name = "backup.zip";
      await dialog(page)
        .getByLabel("Backup (.zip)")
        .setInputFiles({ name, mimeType: "application/zip", buffer: Buffer.from("PK") });
      await dialog(page)
        .getByLabel(/Type “replace”/)
        .fill("replace");
      await dialog(page).getByRole("button", { name: "Replace everything" }).click();
      await expect(dialog(page)).toHaveCount(0);
      const progress = page.getByRole("progressbar", { name: "Restore progress" });
      await expect(progress).toBeInViewport({ ratio: 1 });
      // Nor is it behind the phone's navigation.
      const seen = await progress.evaluate((el) => {
        const box = el.getBoundingClientRect();
        const top = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
        return el.contains(top) || top?.contains(el);
      });
      expect(seen).toBe(true);
    });

    test("the top 25 opened by its address: the page stays when it closes", async ({ page }) => {
      await signIn(page);
      await fakeCharts(page);
      await page.goto("/?timeframe=all-time&top=artists");
      await expect(dialog(page).getByRole("listitem")).toHaveCount(25);
      await lengthen(page);
      expect(await scrollY(page)).toBe(0);
      await wheelAt(page, 100, 5);
      expect(await still(page)).toBe(0);
      // As after a reload further down, where Show more is out of view.
      const y = await page.evaluate(() => {
        window.scrollTo(0, document.documentElement.scrollHeight);
        return window.scrollY;
      });
      await page.keyboard.press("Escape");
      await expect(dialog(page)).toHaveCount(0);
      await expect(opener(page, TOP_ARTISTS)).toBeFocused();
      expect(await still(page)).toBe(y);
      await expectScrolls(page, -300);
    });

    test("leaving the page with a modal open leaves nothing locked", async ({ page }) => {
      await openPage(page, SHORT);
      await page.goto("/settings/rewind");
      await page
        .getByRole("navigation", { name: "Settings sections" })
        .getByRole("link", { name: "Guest access" })
        .click();
      await opener(page, SHORT).click();
      await expect(dialog(page)).toBeVisible();
      await page.goBack();
      await expect(page).toHaveURL(/\/settings\/rewind$/);
      await expect(dialog(page)).toHaveCount(0);
      await lengthen(page);
      await expectScrolls(page);
    });

    test("closing and reopening at once: locked while open, free afterwards", async ({ page }) => {
      const y = await openScrolled(page, SHORT);
      for (let i = 0; i < 3; i++) {
        await page.keyboard.press("Escape");
        await page.keyboard.press("Enter"); // on the opener, which has the focus again
      }
      await expect(dialog(page)).toBeVisible();
      await wheelAt(page, 5, 5);
      expect(await still(page)).toBe(y);
      await page.keyboard.press("Escape");
      await expect(dialog(page)).toHaveCount(0);
      expect(await still(page)).toBe(y);
      await expectScrolls(page);
    });
  });
}

// focused is what has the focus: "Close", "body" (the modal's scrolling part), another part of the modal, or "outside".
const focused = (page: Page) =>
  page.evaluate(() => {
    const el = document.activeElement;
    if (!el?.closest("dialog")) return "outside";
    if (el.matches(".overflow-y-auto")) return "body";
    return el.getAttribute("aria-label") ?? el.textContent?.trim() ?? el.tagName;
  });

// expectRing expects the 2 CSS pixels of the focus ring at the middle of each edge of the modal's scrolling part, all four read from one
// picture of the window. A failure says which pixels there were.
async function expectRing(page: Page) {
  const box = await body(page).boundingBox();
  if (!box) throw new Error("no box");
  const ring = await page.evaluate(() => {
    const ctx = document.createElement("canvas").getContext("2d");
    if (!ctx) throw new Error("no canvas");
    ctx.fillStyle = getComputedStyle(document.documentElement).getPropertyValue("--color-focus");
    ctx.fillRect(0, 0, 1, 1);
    return [...ctx.getImageData(0, 0, 1, 1).data].slice(0, 3);
  });
  const density = await page.evaluate(() => window.devicePixelRatio);
  // While the page behind is scrolled by half a pixel or more beyond a whole one, Playwright's picture of Firefox has a modal 1 px too low;
  // the window itself doesn't (seen in a trace's video). How far it is scrolled depends on the page's texts and the fonts.
  await page.evaluate(() => {
    window.scrollTo(0, Math.round(window.scrollY));
  });
  await settled(page);
  const { width, height, data } = decodePng(await page.screenshot());
  const [midX, midY] = [box.x + box.width / 2, box.y + box.height / 2];
  // 5 px across each edge, from 1 px outside it, hold the ring's 2 px: the first of them, and the way to the next.
  const edges = {
    top: [midX, box.y - 1, 0, 1],
    right: [box.x + box.width - 4, midY, 1, 0],
    bottom: [midX, box.y + box.height - 4, 0, 1],
    left: [box.x - 1, midY, 1, 0],
  } as const;
  const seen: Record<string, number> = {};
  const pixels: string[] = [];
  for (const [edge, [x, y, right, down]] of Object.entries(edges)) {
    const line: number[][] = [];
    for (let i = 0; i < 5 * density; i++) {
      const [px, py] = [Math.round(x) * density + i * right, Math.round(y) * density + i * down];
      if (px < 0 || py < 0 || px >= width || py >= height) continue; // the modal ends where the window does
      const at = (py * width + px) * 4;
      line.push([...data.subarray(at, at + 3)]);
    }
    seen[edge] =
      line.filter((pixel) => ring.every((v, c) => Math.abs((pixel[c] ?? 0) - v) <= 40)).length /
      density;
    pixels.push(`${edge} ${line.map((pixel) => pixel.join(",")).join(" ")}`);
  }
  expect(
    seen,
    `the ring is ${ring.join(",")}, the box ${JSON.stringify(box)}, the picture ${String(width)} × ${String(height)}; its pixels, left to right or downwards: ${pixels.join("; ")}`,
  ).toEqual({ top: 2, right: 2, bottom: 2, left: 2 });
}

// docs/design.md (Modals): the focus starts on Close; where the modal scrolls, one Tab moves it to the scrolling part, and the
// keys scroll that.
test.describe("the keyboard", () => {
  test.use({ viewport: PHONE });

  for (const modal of [LONG, TOP_ARTISTS])
    test(`${modal.name}: one Tab, and the keys scroll it to its end`, async ({ page }) => {
      const y = await openScrolled(page, modal);
      expect(await focused(page)).toBe("Close");
      await page.keyboard.press("Tab");
      await expect(body(page)).toBeFocused();
      await expect(body(page)).toHaveRole("group");
      await expect(body(page)).toHaveAccessibleName(
        `Content of ${modal.name.replace(" All time", "")}`,
      );
      for (const key of ["Space", "PageDown", "ArrowDown"]) {
        await page.keyboard.press("Home");
        await expect.poll(() => bodyAt(page)).toBe("top");
        for (let i = 0; i < 60 && (await bodyAt(page)) !== "end"; i++) {
          await page.keyboard.press(key);
          await settled(page);
        }
        await expect.poll(() => bodyAt(page), key).toBe("end");
        await page.keyboard.press(key);
        expect(await still(page), key).toBe(y);
      }
      await page.keyboard.press("Home");
      await expect.poll(() => bodyAt(page)).toBe("top");
      await page.keyboard.press("End");
      await expect.poll(() => bodyAt(page)).toBe("end");
      await page.keyboard.press("End");
      expect(await still(page), "End").toBe(y);
    });

  test("a short modal's body is no Tab stop", async ({ page }) => {
    await openScrolled(page, SHORT);
    expect(await focused(page)).toBe("Close");
    for (let i = 0; i < 3; i++) {
      await page.keyboard.press("Tab");
      expect(await focused(page)).not.toBe("body");
    }
  });

  // The rows come after the modal has opened, and 3 of them need no scrolling where the 25 of the skeleton did.
  for (const total of [60, 3])
    test(`the top 25 while it loads, and then with ${String(total)} artists`, async ({ page }) => {
      await signIn(page);
      let release: () => void = () => undefined;
      const held = new Promise<void>((done) => {
        release = done;
      });
      await page.route(/\/api\/stats\/top-artists\?/, async (route) => {
        await held;
        await artistsOf(total)(route);
      });
      await page.goto("/?timeframe=all-time&top=artists");
      await helpOpened(page, "Top artists All time");
      await expect(dialog(page).getByRole("status")).toHaveText(/^Loading/);
      expect(await focused(page)).toBe("Close");
      await page.keyboard.press("Tab");
      await expect(body(page)).toBeFocused();
      await page.keyboard.press("End");
      await expect.poll(() => bodyAt(page)).toBe("end");

      release();
      await expect(dialog(page).getByRole("listitem")).toHaveCount(Math.min(total, 25));
      await settled(page);
      await expect(body(page)).toBeFocused();
      await expect(body(page)).toHaveAttribute("tabindex", total === 3 ? "-1" : "0");
      await page.keyboard.press("End");
      if (total > 3) await expect.poll(() => bodyAt(page)).toBe("end");
      expect(await still(page)).toBe(0);
      // Still in the modal: the way back is Close.
      await page.keyboard.press("Shift+Tab");
      expect(await focused(page)).toBe("Close");
    });

  test("a window made smaller and larger while a modal is open", async ({ page }) => {
    const [tall, low] = [
      { width: 390, height: 900 },
      { width: 390, height: 500 },
    ];
    await page.setViewportSize(tall);
    await openScrolled(page, LONG);
    await expect(body(page)).toHaveAttribute("tabindex", "-1");
    await page.setViewportSize(low);
    await expect(body(page)).toHaveAttribute("tabindex", "0");
    await page.keyboard.press("Tab");
    await expect(body(page)).toBeFocused();
    await page.setViewportSize(tall); // as a phone turned back
    await expect(body(page)).toHaveAttribute("tabindex", "-1");
    await expect(body(page)).toBeFocused();
    await page.setViewportSize(low);
    await expect(body(page)).toHaveAttribute("tabindex", "0");
    await page.keyboard.press("End");
    await expect.poll(() => bodyAt(page)).toBe("end");
  });

  test("Tab reaches the fields in a long modal, in order", async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 500 });
    await openScrolled(page, RESTORE);
    const inOrder = await dialog(page).evaluate((d) =>
      [...d.querySelectorAll<HTMLElement>("*")]
        .filter((el) => el.tabIndex === 0 && !el.matches(":disabled"))
        .map((el) => el.outerHTML.slice(0, 80)),
    );
    expect(inOrder.length).toBeGreaterThan(3);
    const reached: string[] = [];
    for (let i = 0; i < inOrder.length - 1; i++) {
      await page.keyboard.press("Tab");
      reached.push(await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80) ?? ""));
    }
    // Safari's engine leaves links out, by its own setting; all else comes in the order of the page.
    const links = (all: string[]) => all.filter((el) => !el.startsWith("<a "));
    const expected = links(inOrder.slice(1));
    expect(links(reached).slice(0, expected.length)).toEqual(expected);
  });

  for (const [size, viewport] of [
    ["desktop", DESKTOP],
    ["phone", PHONE],
  ] as const)
    test(`the scrolling part's focus ring is all there, ${size}`, async ({ page }) => {
      await page.setViewportSize(viewport);
      await openScrolled(page, LONG);
      await page.keyboard.press("Tab");
      await expect(body(page)).toBeFocused();
      await expectRing(page);
      await expectAccessible(page);
    });

  // Covers are positioned, so they would be painted over a ring that is the scrolling part's own.
  test("the focus ring stays over the covers that scroll past", async ({ page }) => {
    await openScrolled(page, TOP_ARTISTS);
    await page.keyboard.press("Tab");
    await expect(body(page)).toBeFocused();
    await body(page).evaluate((el) => {
      el.scrollTop = 100; // the lead cover crosses the top edge
    });
    await settled(page);
    await expectRing(page);
  });
});

// Only Chromium can simulate a finger that scrolls (its DevTools protocol). Firefox and Safari's engine are not tested with touch
// here, nor is any browser's momentum or rubber-banding: that takes a real phone (#153).
test.describe("a finger", () => {
  test.use({ viewport: PHONE, hasTouch: true });
  test.skip(({ browserName }) => browserName !== "chromium", "only Chromium simulates touch");

  // drag puts a finger down at a point, moves it by a distance (up where it is negative: the page scrolls down) and lifts it.
  // It stays on the screen: a longer way takes more than one drag.
  async function drag(page: Page, [x, y]: [number, number], by: number) {
    const session = await page.context().newCDPSession(page);
    const touch = (type: "touchStart" | "touchMove" | "touchEnd", at?: number) =>
      session.send("Input.dispatchTouchEvent", {
        type,
        touchPoints: at === undefined ? [] : [{ x, y: at }],
      });
    await touch("touchStart", y);
    const steps = 5;
    for (let i = 1; i <= steps; i++) {
      await touch("touchMove", y + (by * i) / steps);
      await settled(page);
    }
    await touch("touchEnd");
    await session.detach();
  }

  test("scrolls the page while no modal is open", async ({ page }) => {
    await openPage(page, SHORT);
    const y = await scrollY(page);
    await drag(page, [200, 500], -300);
    expect(await still(page)).toBeGreaterThan(y + 150);
  });

  for (const modal of [LONG, SHORT, TOP_ARTISTS])
    test(`${modal.name}: scrolls only the modal`, async ({ page }) => {
      const y = await openScrolled(page, modal);
      const { end } = await bodyScroll(page);
      const inside = await middle(page, "body");
      const places: Record<string, [number, number]> = {
        "the header": await middle(page, "header"),
        ...(modal === TOP_ARTISTS ? {} : { "the scrim": [200, 30] }), // it fills a phone's screen
      };
      for (const [name, place] of Object.entries(places))
        for (const by of [-200, 200]) {
          await drag(page, place, by);
          expect(await still(page), `${name}, ${String(by)}`).toBe(y);
        }
      // To the end and on past it, and back.
      for (const by of [-250, 250]) {
        // As many drags as it takes, and two more.
        const there = by < 0 && end > 0 ? "end" : "top";
        for (let i = 0; i < 20 && (await bodyAt(page)) !== there; i++) await drag(page, inside, by);
        for (let i = 0; i < 2; i++) await drag(page, inside, by);
        await expect.poll(() => bodyAt(page)).toBe(there);
        expect(await still(page), `the body, ${String(by)}`).toBe(y);
      }
    });
});
