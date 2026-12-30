import { expect, test, type Page } from "@playwright/test";

import { csrf, signIn } from "./helpers";
import { background, firstPaint, LIGHT, MOSS, SAND, store } from "./themes";

// The admin's theme (ADR-0035): on every page and device of theirs, and on no guest's. In a project of its own, since the other tests share the server and
// look at pages in the default colors.
test.describe.configure({ mode: "serial" });

async function choose(page: Page, theme: string) {
  const r = await page.request.put("/api/settings/theme", { headers: csrf, data: { theme } });
  expect(r.status()).toBe(200);
}

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
});

test.afterAll(async ({ browser }) => {
  const page = await browser.newPage();
  await signIn(page);
  await choose(page, "automatic");
  await page.close();
});

test("the admin's theme follows them: another tab, another device, the first paint; not to a guest", async ({
  page,
  context,
  browser,
}) => {
  await signIn(page);
  await page.goto("/settings/appearance");
  const second = await context.newPage();
  await second.goto("/settings/appearance");
  await expect(second.getByRole("radio", { name: "Default light" })).toBeEnabled();

  await page.getByRole("radio", { name: "Moss" }).check();
  await expect.poll(() => background(page)).toBe(MOSS);
  await expect.poll(() => background(second)).toBe(MOSS);
  expect(await firstPaint(second, "/")).toBe(MOSS);
  expect(await background(second)).toBe(MOSS); // and the app leaves it

  const away = await browser.newContext({ colorScheme: "light" });
  const device = await away.newPage();
  await device.goto("/");
  await expect(device.getByRole("banner")).toBeVisible();
  expect(await background(device)).toBe(LIGHT); // a guest so far
  await signIn(device);
  await device.goto("/");
  await expect.poll(() => background(device)).toBe(MOSS);
  await away.close();
});

// The browser forgets the admin's look at the sign-out, so not even the next page's first paint has it.
test("after a sign-out the browser has its own choice again", async ({ page }) => {
  await signIn(page);
  await choose(page, "moss");
  await page.goto("/settings/account");
  await store(page, "cassetta.theme", "sand");
  await expect.poll(() => background(page)).toBe(MOSS);
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect.poll(() => background(page)).toBe(SAND);
  expect(await page.evaluate(() => localStorage.getItem("cassetta.admin-theme"))).toBeNull();
  expect(await firstPaint(page, "/")).toBe(SAND);
});

// The shade behind a modal was a fixed color before there were themes: now half the theme's text color, or black in a dark theme.
for (const [theme, want] of [
  ["default-light", [27, 25, 22, 0.5]],
  ["default-dark", [0, 0, 0, 0.6]],
  ["sand", [35, 32, 16, 0.5]],
  ["moss", [0, 0, 0, 0.6]],
] as const)
  test(`the shade behind a modal: ${theme}`, async ({ page }) => {
    await signIn(page); // a guest has no Show more
    await choose(page, theme);
    await page.goto("/settings/info");
    await expect
      .poll(() => page.evaluate(() => localStorage.getItem("cassetta.admin-theme")))
      .toBe(JSON.stringify(theme));
    await page.goto("/?top=artists");
    await expect(page.getByRole("dialog")).toBeVisible();
    const color = await page.evaluate(
      () => getComputedStyle(document.querySelector("dialog")!, "::backdrop").backgroundColor,
    );
    const parts = (color.match(/[\d.]+/g) ?? []).map(Number);
    const rgb = parts
      .slice(0, 3)
      .map((v) => (color.startsWith("color(") ? Math.round(v * 255) : v));
    expect([...rgb, parts[3]]).toEqual(want);
  });
