import { expect, type Page } from "@playwright/test";

import { e2eBrowser } from "../browser";
import { test } from "./fixtures";
import { dialog } from "./help";
import { settled, signIn } from "./helpers";
import {
  clickOpener,
  fakeCharts,
  lengthen,
  LONG,
  type Modal,
  opener,
  openPage,
  RESTORE,
  SHORT,
  TOP_ARTISTS,
} from "./modal";

// docs/design.md (Modals), #153: the page doesn't shift sideways when a modal opens or closes, where the scrollbar takes up
// space. Headless browsers hide it or lay it over the page, so here each one shows it: Chromium without Playwright's flag, WebKit with a
// width of its own (withScrollbar), Firefox by a preference. Each test first checks that it does take up space.
const { name: browser } = e2eBrowser(process.env);
test.use({
  launchOptions:
    browser === "chromium"
      ? { ignoreDefaultArgs: ["--hide-scrollbars"] }
      : browser === "firefox"
        ? {
            firefoxUserPrefs: {
              "ui.useOverlayScrollbars": 0,
              "widget.gtk.overlay-scrollbars.enabled": false,
            },
          }
        : {},
});

// Playwright's headless Firefox hides every scrollbar with a style of its own that nothing overrides, so there these tests can only
// be skipped. With a window they run, also on a virtual screen:
// cd e2e && env -u WAYLAND_DISPLAY GDK_BACKEND=x11 E2E_BROWSER=firefox xvfb-run -a -s "-screen 0 2400x2100x24" npx playwright test --headed --workers=1 modal-scrollbar
test.skip(
  ({ headless }) => browser === "firefox" && headless,
  "headless Firefox can't show a scrollbar",
);

// withScrollbar gives WebKit a scrollbar like a desktop's.
async function withScrollbar(page: Page) {
  if (browser !== "webkit") return;
  await page.addInitScript(() => {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(
      "::-webkit-scrollbar { width: 15px } ::-webkit-scrollbar-thumb { background: #888 }",
    );
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
  });
}

const scrollbar = (page: Page) =>
  page.evaluate(() => window.innerWidth - document.documentElement.getBoundingClientRect().width);

// places are the left and right edges of the page's parts, and of all that is fixed or sticky: only that isn't moved by the
// page's own padding. The modal itself isn't part of the page.
const places = (page: Page) =>
  page.evaluate(() => {
    const parts = ["header", "nav", "main", "main h1", "main section"].map(
      (part) => [part, document.querySelector(part)] as const,
    );
    const placed = [...document.querySelectorAll("#root *")]
      .filter((el) => /fixed|sticky/.test(getComputedStyle(el).position) && !el.closest("dialog"))
      .map((el, i) => [`${getComputedStyle(el).position} ${el.tagName} ${String(i)}`, el] as const);
    return Object.fromEntries(
      [...parts, ...placed].map(([name, el]) => {
        const box = el?.getBoundingClientRect();
        return [name, [box?.left, box?.right]];
      }),
    );
  });

// gap is the space the locked page keeps free for its scrollbar.
const gap = (page: Page) =>
  page.evaluate(() => getComputedStyle(document.documentElement).paddingRight);

const leftOver = (page: Page) =>
  page.evaluate(() => document.documentElement.getAttribute("style") ?? "");

async function close(page: Page) {
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
}

const SHORT_PAGE = "a page without a scrollbar";
const LONG_PAGE = "a page with a scrollbar";

// 1300 px, not 1280: WebKit leaves the scrollbar out of media queries, so within its width of a breakpoint (1280 px) the page's layout
// changes when the scrollbar goes. Nothing here can prevent that.
for (const [what, width, height, modals] of [
  [LONG_PAGE, 1300, 600, [LONG, RESTORE, TOP_ARTISTS]],
  // The navigation is a bar across the bottom.
  [LONG_PAGE, 600, 600, [SHORT, TOP_ARTISTS]],
  // Wider than 1920 px, the content's width depends on the window's (--container-content).
  [LONG_PAGE, 2200, 600, [SHORT, TOP_ARTISTS]],
  [SHORT_PAGE, 1300, 1900, [LONG, RESTORE, TOP_ARTISTS]],
  [SHORT_PAGE, 2200, 1900, [SHORT, TOP_ARTISTS]],
] as [string, number, number, Modal[]][])
  for (const modal of modals)
    test(`${what}, ${String(width)} px wide: ${modal.name} shifts nothing`, async ({ page }) => {
      await page.setViewportSize({ width, height });
      await withScrollbar(page);
      await openPage(page, modal, what === LONG_PAGE);
      if (what === LONG_PAGE) {
        expect(await scrollbar(page)).toBeGreaterThan(5);
        await opener(page, modal).scrollIntoViewIfNeeded();
      } else expect(await scrollbar(page)).toBe(0);
      const before = await places(page);
      for (let i = 0; i < 2; i++) {
        await clickOpener(page, modal);
        expect(await places(page), "open").toEqual(before);
        await close(page);
        expect(await places(page), "closed").toEqual(before);
      }
    });

// Opened by its address, the page behind is still loading, and gets its scrollbar only while the modal is open.
test("the top 25 opened by its address: closing shifts nothing", async ({ page }) => {
  await page.setViewportSize({ width: 1300, height: 600 });
  await withScrollbar(page);
  await signIn(page);
  await fakeCharts(page);
  await page.goto("/?timeframe=all-time&top=artists");
  await expect(dialog(page).getByRole("listitem")).toHaveCount(25);
  await expect(page.locator("main section").first()).toBeAttached();
  const open = await places(page);
  await close(page);
  expect(await scrollbar(page)).toBeGreaterThan(5);
  expect(await places(page)).toEqual(open);
});

test("closed and reopened at once, the space kept free is the same", async ({ page }) => {
  await page.setViewportSize({ width: 1300, height: 600 });
  await withScrollbar(page);
  await openPage(page, SHORT);
  const wide = await scrollbar(page);
  expect(wide).toBeGreaterThan(5);
  await opener(page, SHORT).scrollIntoViewIfNeeded();
  const before = await places(page);
  await clickOpener(page, SHORT);
  expect(await gap(page)).toBe(`${String(wide)}px`);
  for (let i = 0; i < 3; i++) {
    await page.keyboard.press("Escape");
    await page.keyboard.press("Enter"); // on the opener, which has the focus again
    await expect(dialog(page)).toBeVisible();
    expect(await gap(page)).toBe(`${String(wide)}px`);
    expect(await places(page)).toEqual(before);
  }
  await close(page);
  expect(await gap(page)).toBe("0px");
  expect(await leftOver(page)).toBe("");
});

test("the window made smaller and larger while a modal is open leaves nothing behind", async ({
  page,
}) => {
  const [tall, low] = [
    { width: 1300, height: 1900 },
    { width: 1300, height: 600 },
  ];
  await page.setViewportSize(tall);
  await withScrollbar(page);
  await openPage(page, SHORT, false);
  const scrolls = async () => (await scrollbar(page)) > 5;
  expect(await scrolls()).toBe(false);
  for (const sizes of [[low], [low, tall], [low, tall, low]]) {
    await page.setViewportSize(tall);
    await clickOpener(page, SHORT);
    expect(await gap(page)).toBe("0px");
    for (const size of sizes) {
      await page.setViewportSize(size);
      await expect.poll(async () => (await gap(page)) !== "0px").toBe(size === low);
    }
    const open = await places(page);
    await close(page);
    expect(await scrolls()).toBe(sizes.at(-1) === low);
    expect(await places(page)).toEqual(open);
    expect(await gap(page)).toBe("0px");
    expect(await leftOver(page)).toBe("");
  }
});

// The overview is shorter where it is narrower (its covers are as tall as wide), so in a window of just the right height it needs a
// scrollbar only because it has none. The space kept free must not go back and forth.
test("a page that a scrollbar makes just fit stays still", async ({ page }) => {
  await page.setViewportSize({ width: 1300, height: 400 });
  await withScrollbar(page);
  await openPage(page, TOP_ARTISTS, false);
  await expect(page.locator("main").getByRole("listitem").first()).toBeVisible();
  const wide = await scrollbar(page);
  const heights = await page.evaluate((wide) => {
    const root = document.documentElement;
    root.style.overflow = "hidden";
    const without = root.scrollHeight;
    root.style.paddingRight = `${String(wide)}px`;
    const withOne = root.scrollHeight;
    root.removeAttribute("style");
    return { without, withOne };
  }, wide);
  expect(heights.without - heights.withOne).toBeGreaterThanOrEqual(3);
  await page.setViewportSize({ width: 1300, height: heights.without - 2 });
  await settled(page);
  const before = await places(page);
  expect(await scrollbar(page)).toBe(wide);
  await clickOpener(page, TOP_ARTISTS);
  const gaps = await page.evaluate(async () => {
    const seen = new Set<string>();
    for (let i = 0; i < 20; i++) {
      await new Promise((done) => requestAnimationFrame(done));
      seen.add(getComputedStyle(document.documentElement).paddingRight);
    }
    return [...seen];
  });
  expect(gaps).toEqual([`${String(wide)}px`]);
  expect(await places(page)).toEqual(before);
});

// Rewind opens no modal today. Below 768 px its header sticks to the top, across the page: checked with a dialog put into the page.
test("Rewind's sticky header stays in place behind a modal", async ({ page }) => {
  await page.setViewportSize({ width: 600, height: 600 });
  await withScrollbar(page);
  await signIn(page);
  await page.goto("/rewind/2023");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: /^Loading / })).toHaveCount(0);
  await lengthen(page);
  const wide = await scrollbar(page);
  expect(wide).toBeGreaterThan(5);
  await page.evaluate(() => {
    window.scrollTo(0, 800);
  });
  await settled(page);
  const before = await places(page);
  expect(Object.keys(before).filter((k) => k.startsWith("sticky"))).not.toEqual([]);
  await page.evaluate((wide) => {
    document.documentElement.style.setProperty("--page-scrollbar", `${String(wide)}px`);
    const modal = document.createElement("dialog");
    document.body.append(modal);
    modal.showModal();
  }, wide);
  await settled(page);
  expect(await scrollbar(page)).toBe(0);
  expect(await places(page)).toEqual(before);
});
