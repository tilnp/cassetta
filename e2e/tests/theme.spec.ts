import { expect, test, type Page } from "@playwright/test";

import { signIn } from "./helpers";

// Themes in a browser (ADR-0035). The rules of the colors are in web/src/theme/ and web/src/styles/tokens.test.ts.

const background = (page: Page) =>
  page.evaluate(() => getComputedStyle(document.body).backgroundColor);

const LIGHT = "rgb(246, 244, 240)";
const DARK = "rgb(18, 17, 16)";
const MOSS = "rgb(14, 20, 12)";
const SAND = "rgb(251, 248, 230)";

// firstPaint opens path with the app's bundle held back, so the page has only what the browser paints before the app runs, and returns its background.
async function firstPaint(page: Page, path: string): Promise<string> {
  let release = () => {};
  const held = new Promise<void>((done) => (release = done));
  await page.route(/\/assets\/index-.*\.js$/, async (route) => {
    await held;
    await route.continue();
  });
  await page.goto(path, { waitUntil: "commit" });
  await page.waitForFunction(() => document.querySelector("#root") !== null);
  const color = await background(page);
  expect(await page.locator("#root").innerHTML()).toBe(""); // the app hasn't run
  release();
  await expect(page.getByRole("banner")).toBeVisible();
  await page.unrouteAll({ behavior: "wait" });
  return color;
}

const store = (page: Page, key: string, value: string) =>
  page.evaluate(([k, v]) => localStorage.setItem(k, v), [key, value] as const);

for (const [scheme, want] of [
  ["light", LIGHT],
  ["dark", DARK],
] as const)
  test(`without a choice the first paint has the system's scheme: ${scheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    expect(await firstPaint(page, "/")).toBe(want);
  });

test("a guest's theme is there at the first paint, in a second tab too", async ({
  page,
  context,
}) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/settings/appearance");
  await store(page, "cassetta.theme", "moss");
  expect(await firstPaint(page, "/")).toBe(MOSS);
  expect(await background(page)).toBe(MOSS); // and the app leaves it

  const second = await context.newPage();
  await second.emulateMedia({ colorScheme: "light" });
  expect(await firstPaint(second, "/settings/appearance")).toBe(MOSS);
});

test("the admin's look is there at the first paint", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await signIn(page);
  await page.goto("/settings/appearance");
  await store(page, "cassetta.theme", "moss");
  await store(page, "cassetta.admin-theme", '"sand"');
  expect(await firstPaint(page, "/")).toBe(SAND);
});
