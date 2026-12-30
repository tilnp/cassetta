import { expect, type Page } from "@playwright/test";

// What the tests of themes share (theme.spec.ts, admin-theme.spec.ts).
export const background = (page: Page) =>
  page.evaluate(() => getComputedStyle(document.body).backgroundColor);

export const LIGHT = "rgb(246, 244, 240)";
export const DARK = "rgb(18, 17, 16)";
export const MOSS = "rgb(14, 20, 12)";
export const SAND = "rgb(251, 248, 230)";

// firstPaint opens path with the app's bundle held back, so the page has only what the browser paints before the app runs, and returns its background.
export async function firstPaint(page: Page, path: string): Promise<string> {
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

export const store = (page: Page, key: string, value: string) =>
  page.evaluate(([k, v]) => localStorage.setItem(k, v), [key, value] as const);
