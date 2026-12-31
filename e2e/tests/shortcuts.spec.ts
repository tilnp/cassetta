import { expect, type Locator, type Page } from "@playwright/test";

import { SHORTCUTS, type ShortcutId } from "../../web/src/shortcuts/registry.ts";
import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { expectAccessible, pressShortcut, settled, shortcuts, signIn } from "./helpers";

// The keyboard shortcuts (ADR-0036) in a real browser, whose own use of a key comes into play. The keys come from the registry. The admin's switch is in
// admin-shortcuts.spec.ts; every single rule in web/src/shortcuts/.

const nav = (page: Page, name: string) => page.getByRole("navigation", { name, exact: true });
const list = (page: Page) => page.getByRole("dialog", { name: "Keyboard shortcuts" });
const said = (page: Page) => page.locator("[data-shortcuts]");
const box = (page: Page) => page.getByRole("checkbox", { name: "Keyboard shortcuts" });

// beside is the link before or after the current one in a row of links.
async function beside(row: Locator, by: -1 | 1): Promise<Locator> {
  const links = row.getByRole("link");
  await expect(row.locator("[aria-current]")).toHaveCount(1);
  const at = await links.evaluateAll((all) =>
    all.findIndex((a) => a.getAttribute("aria-current") !== null),
  );
  expect(at + by).toBeGreaterThanOrEqual(0);
  return links.nth(at + by);
}

for (const role of ["admin", "guest"] as const)
  test(`every shortcut leads the ${role} where a link leads`, async ({ page }) => {
    const pressed = new Set<ShortcutId>();
    const press = async (id: ShortcutId) => {
      pressed.add(id);
      await pressShortcut(page, id);
    };
    // A page's letter: its link has the focus after it, and is the current one.
    const opens = async (id: ShortcutId, name: string, address: RegExp, title: RegExp) => {
      await press(id);
      await expect(page).toHaveURL(address);
      await expect(page).toHaveTitle(title);
      const link = nav(page, "Main").getByRole("link", { name });
      await expect(link).toBeFocused();
      await expect(link).toHaveAttribute("aria-current", "page");
    };
    // A step in a row of links: to the address of the one beside, said by its title, with the focus where it was.
    const steps = async (id: ShortcutId, to: Locator, name: (link: Locator) => Promise<string>) => {
      const href = (await to.getAttribute("href")) ?? "none";
      const want = await name(to);
      const focused = await page.evaluateHandle(() => document.activeElement);
      await press(id);
      await expect(page).toHaveURL(href);
      await expect(said(page)).toHaveText(want);
      expect(await page.evaluate((el) => el === document.activeElement, focused)).toBe(true);
    };
    // The next step starts from here, so the row must have its new current link first.
    const along = async (id: ShortcutId, row: string, by: -1 | 1) => {
      const link = await beside(nav(page, row), by);
      await steps(id, link, title);
      await expect(link).toHaveAttribute("aria-current", "true");
    };
    const title = async (link: Locator) => (await link.getAttribute("title")) ?? "none";
    const stepped = async (link: Locator) => (await title(link)).replace(/^(Previous|Next): /, "");

    if (role === "admin") await signIn(page);
    await page.goto("/about");
    await shortcuts(page);
    await expect(nav(page, "Main").getByRole("link", { name: "Rewind" })).toBeVisible();

    await opens("page.settings", "Settings", /\/settings\/appearance$/, /^Appearance · Settings/);
    for (const [id, by] of [
      ["settings.next", 1],
      ["settings.previous", -1],
    ] as const) {
      const tab = await beside(nav(page, "Settings sections"), by);
      const href = (await tab.getAttribute("href")) ?? "none";
      await press(id);
      await expect(page).toHaveURL(href);
      const now = nav(page, "Settings sections").locator("[aria-current]");
      await expect(now).toHaveAttribute("href", href);
      await expect(now).toBeFocused();
    }

    await opens("page.overview", "Home", /\/$/, /^Overview/);
    await along("overview.next", "Timeframe", 1);
    await along("overview.previous", "Timeframe", -1);

    await opens("page.rewind", "Rewind", /\/rewind\/\d{4}$/, /Rewind/);
    const heading = page.getByRole("heading", { level: 1 });
    const newest = await heading.innerText();
    const period = (name: RegExp) =>
      nav(page, "Previous and next period").getByRole("link", { name });
    await steps("rewind.previous", period(/^Previous/), stepped);
    await expect(heading).not.toHaveText(newest);
    await steps("rewind.next", period(/^Next/), stepped);
    await expect(heading).toHaveText(newest);
    await along("rewind.shorter", "Kind of period", -1);
    await along("rewind.longer", "Kind of period", 1);

    await opens("page.about", "About", /\/about$/, /^About/);
    await press("list");
    await expect(list(page)).toBeVisible();
    await expect(list(page).getByRole("button", { name: "Close" })).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(list(page)).toHaveCount(0);
    await expect(nav(page, "Main").getByRole("link", { name: "About" })).toBeFocused();

    expect([...pressed].sort()).toEqual(SHORTCUTS.map((s) => s.id).sort());
  });

const everyKey = async (page: Page) => {
  for (const { id } of SHORTCUTS) await pressShortcut(page, id);
};

test("a field takes the keys as text, and an open list lets none through", async ({ page }) => {
  await page.goto("/settings/sign-in");
  await shortcuts(page);
  const field = page.getByLabel("Password");
  await field.focus();
  await everyKey(page);
  await expect(field).toHaveValue("orsa?");
  await expect(page).toHaveURL("/settings/sign-in");
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await page.goto("/");
  await shortcuts(page);
  await expect(nav(page, "Timeframe")).toBeVisible();
  await pressShortcut(page, "list");
  await expect(list(page)).toBeVisible();
  await everyKey(page);
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("dialog")).toHaveCount(1);
});

test("a date field and the heatmap keep the arrow keys", async ({ page }) => {
  await signIn(page);
  await page.goto("/?timeframe=custom&from=2023-11-01&to=2023-11-30");
  await shortcuts(page);
  await page.getByLabel("From").focus();
  await pressShortcut(page, "overview.previous");
  await pressShortcut(page, "overview.next");
  await expect(page).toHaveURL(/timeframe=custom/);

  await page.getByRole("grid", { name: /^Plays per day/ }).focus();
  await pressShortcut(page, "overview.previous");
  await expect(page.getByRole("tooltip")).toBeVisible();
  await expect(page).toHaveURL(/timeframe=custom/);
  await page.getByRole("grid", { name: /^Plays per day/ }).blur();
  await pressShortcut(page, "overview.previous"); // and now it is the page's
  await expect(page).toHaveURL("/?timeframe=all-time");
});

// As a guest: Shift with an arrow chooses the next theme, which for the admin would be every page's on the server that the tests share.
test("a radio button keeps the arrow keys, with Shift too", async ({ page }) => {
  await page.goto("/settings/appearance");
  await shortcuts(page);
  await page.getByRole("radio", { checked: true }).focus();
  await pressShortcut(page, "settings.next");
  await pressShortcut(page, "settings.previous");
  await expect(page).toHaveURL("/settings/appearance");
});

test("a held key opens its page once, and one with Ctrl or Alt isn't ours", async ({ page }) => {
  await page.goto("/about");
  await shortcuts(page);
  await page.keyboard.press("Control+a"); // selects the page
  await page.keyboard.press("Alt+o");
  await expect(page).toHaveURL("/about");
  await page.evaluate(() => getSelection()?.removeAllRanges());
  const before = await page.evaluate(() => history.length);
  for (let i = 0; i < 5; i++) await page.keyboard.down("o"); // from the second one on it repeats
  await page.keyboard.up("o");
  await expect(page).toHaveURL("/");
  expect(await page.evaluate(() => history.length)).toBe(before + 1);
});

test("Shift with an arrow extends selected text, and up and down scroll", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 400 });
  await page.goto("/settings/appearance");
  await shortcuts(page);
  await page.keyboard.press("ArrowDown");
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  await expect(page).toHaveURL("/settings/appearance");

  await page.goto("/rewind");
  await shortcuts(page);
  await expect(page).toHaveURL(/\/rewind\/\d{4}$/);
  const address = page.url();
  await expect(nav(page, "Kind of period")).toBeVisible();
  await page.evaluate(() => {
    getSelection()?.selectAllChildren(document.querySelector("h1")!);
  });
  await pressShortcut(page, "rewind.shorter");
  await expect(page).toHaveURL(address);
  await page.evaluate(() => getSelection()?.removeAllRanges());
  await pressShortcut(page, "rewind.shorter");
  await expect(page).not.toHaveURL(address);
});

test("a guest turns them off and on: from the About page, for this browser, in every tab", async ({
  page,
  context,
  browser,
}) => {
  await page.goto("/about");
  await shortcuts(page);
  const second = await context.newPage();
  await second.goto("/");
  await shortcuts(second);

  const button = page.getByRole("button", { name: "Keyboard shortcuts" });
  await button.click();
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();
  await button.click();
  const link = list(page).getByRole("link", { name: "Turn keyboard shortcuts on or off" });
  await link.click();
  await expect(page).toHaveURL("/settings/appearance#keyboard-shortcuts");
  await expect(list(page)).toHaveCount(0);
  await expect(box(page)).toBeFocused();
  await expect(box(page)).toBeInViewport({ ratio: 1 });
  await page.keyboard.press("Space");
  await expect(box(page)).not.toBeChecked();

  for (const tab of [page, second]) {
    await shortcuts(tab, "off");
    const address = tab.url();
    await everyKey(tab);
    expect(tab.url()).toBe(address);
    await expect(tab.getByRole("dialog")).toHaveCount(0);
  }
  await page.goto("/about"); // it is kept
  await shortcuts(page, "off");
  await page.getByRole("button", { name: "Keyboard shortcuts" }).focus();
  await page.keyboard.press("Enter"); // the browser's keys work as before
  await expect(list(page).getByText("Keyboard shortcuts are off.")).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(list(page).getByRole("button", { name: "Close" })).not.toBeFocused();
  await page.keyboard.press("Escape");
  await expect(list(page)).toHaveCount(0);

  const away = await browser.newContext();
  const other = await away.newPage();
  await other.goto("/about");
  await shortcuts(other, "on");
  await away.close();

  await page.goto("/settings/appearance");
  await box(page).check();
  await shortcuts(second, "on");
  await pressShortcut(second, "page.about");
  await expect(second).toHaveURL("/about");
});

// openList opens the list with every row there is: the admin's, on a page that is there at once. Without getByRole, as scripts measure the page afterwards
// (docs/testing.md, The browsers).
async function openList(page: Page) {
  await signIn(page);
  await page.goto("/about");
  await shortcuts(page);
  await expect(page.locator('a[href="/rewind"]')).toBeVisible();
  await pressShortcut(page, "list");
  await expect(page.locator("dialog")).toBeVisible();
  await page
    .locator("dialog")
    .evaluate((d) => Promise.all(d.getAnimations().map((a) => a.finished)));
}

const last = (page: Page) =>
  list(page).getByRole("link", { name: "Turn keyboard shortcuts on or off" });

test("the list's text fits every window, on phones as a sheet", LAYOUT, async ({ page }) => {
  await openList(page);
  const dialog = page.locator("dialog");
  const problems: Record<string, string[]> = {};
  for (const width of [320, 360, 390, 480, 640, 767, 768, 1024, 1280, 1920, 2560]) {
    await page.setViewportSize({ width, height: 900 });
    await settled(page);
    const found = await cutOff(dialog);
    const box = (await dialog.boundingBox())!;
    const phone = width < 768;
    if (Math.abs(box.width - (phone ? width : 640)) > 1) found.push(`${box.width} px wide`);
    if (phone && Math.abs(box.y + box.height - 900) > 1) found.push("not at the bottom");
    if (Math.abs(box.x + box.width / 2 - width / 2) > 1) found.push("not in the middle");
    // A shortcut's keys are on one line, and its row no higher than two lines of text.
    const rows = await dialog.evaluate((d) =>
      [...d.querySelectorAll("dl > div")]
        .filter((row) => {
          const tops = [...row.querySelectorAll("kbd")].map((k) => k.getBoundingClientRect().top);
          return Math.max(...tops) - Math.min(...tops) > 1 || row.clientHeight > 60;
        })
        .map((row) => row.textContent ?? ""),
    );
    if (rows.length > 0) found.push(`rows: ${rows.join(", ")}`);
    if (found.length > 0) problems[width] = found;
  }
  expect(problems).toEqual({});
});

for (const [width, height] of [
  [1280, 360],
  [844, 390], // a phone on its side
  [390, 500],
] as const)
  test(
    `in a low window of ${width} × ${height} the list scrolls to its end`,
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize({ width, height });
      await openList(page);
      const box = (await list(page).boundingBox())!;
      expect(box.y).toBeGreaterThan(0);
      expect(box.y + box.height).toBeLessThanOrEqual(height + 1);
      await expect(last(page)).not.toBeInViewport();
      await list(page).getByRole("group", { name: "Content of Keyboard shortcuts" }).focus();
      await page.keyboard.press("End");
      await expect(last(page)).toBeInViewport({ ratio: 1 });
      await expect(list(page).getByRole("button", { name: "Close" })).toBeInViewport({ ratio: 1 });
    },
  );

for (const [size, viewport] of [
  ["desktop", { width: 1280, height: 900 }],
  ["phone", { width: 390, height: 844 }],
] as const)
  test(`axe: the list, on and off, ${size}`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await openList(page);
    await expectAccessible(page);
    await page.context().clearCookies();
    await page.goto("/settings/appearance");
    await box(page).uncheck();
    await page.goto("/about");
    await shortcuts(page, "off");
    await page.getByRole("button", { name: "Keyboard shortcuts" }).click();
    await expect(list(page).getByText("Keyboard shortcuts are off.")).toBeVisible();
    await expectAccessible(page);
  });

test.describe("on a touch screen", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("the list says that it needs a keyboard", async ({ page, browserName }) => {
    test.skip(browserName !== "chromium", "Playwright's touch screen is a mouse to CSS there");
    await page.goto("/about");
    await page.getByRole("button", { name: "Keyboard shortcuts" }).tap();
    await expect(list(page).getByText(/^You need a keyboard for these/)).toBeVisible();
  });
});

test("with a mouse the list has no line about a keyboard", async ({ page }) => {
  await page.goto("/about");
  await page.getByRole("button", { name: "Keyboard shortcuts" }).click();
  await expect(list(page)).toBeVisible();
  await expect(list(page).getByText(/^You need a keyboard for these/)).toBeHidden();
});
