import { expect, test, type Page } from "@playwright/test";

import { adminPassword } from "../playwright.config";
import { expectAccessible, signIn } from "./helpers";

// Every page passes axe in both color schemes (the overview also with the export's data in all time); the setup page is checked by the first-run project, the only
// time it shows.
// A third entry is the address the page leads on to: axe waits for it, since scanning a page while it is replaced checks
// neither of the two for certain, and now and then crashed Firefox (159).
const guestPages: [string, string, string?][] = [
  ["/", "Overview"],
  ["/?timeframe=all-time", "Overview"],
  ["/login", "Sign in"],
  ["/settings", "Settings", "/settings/appearance"],
  ["/about", "About"],
  ["/no/such/page", "Page not found"],
  ["/rewind/2023-W46", "Week 46, 2023"], // refused: weeks are off
];
const adminPages: [string, string, string?][] = [
  ["/", "Overview"],
  ["/?timeframe=all-time", "Overview"],
  ["/?timeframe=custom&from=2023-11-01&to=2023-11-30", "Overview"],
  ["/?timeframe=all-time&top=artists", "Overview"], // the top 25 dialog
  ["/rewind/2023", "2023"],
  ["/rewind/2010", "2010"], // no listens
  ["/settings/appearance", "Settings"],
  ["/settings/timezone", "Settings"],
  ["/settings/guest-access", "Settings"],
  ["/settings/rewind", "Settings"],
  ["/settings/cover-art", "Settings"],
  ["/settings/sync", "Settings"],
  ["/settings/schedule", "Settings"],
  ["/settings/data", "Settings"],
  ["/settings/data?job=1", "Settings"], // the import's report in Settings › Data
  ["/settings/account", "Settings"],
  ["/settings/info", "About", "/about"], // its address until 0.6
];

async function settled(page: Page, heading: string) {
  await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: /^Loading |^Checking / })).toHaveCount(0);
}

// At the desktop default and at a phone's width (the rail becomes the bottom bar, docs/design.md).
for (const [size, viewport] of [
  ["desktop", null],
  ["phone", { width: 390, height: 844 }],
] as const) {
  test.describe(size, () => {
    if (viewport) test.use({ viewport });

    for (const [path, heading, address = path] of guestPages) {
      test(`axe: ${path} as a guest`, async ({ page }) => {
        await page.goto(path);
        await expect(page).toHaveURL(address);
        await settled(page, heading);
        await expectAccessible(page);
      });
    }

    for (const [path, heading, address = path] of adminPages) {
      test(`axe: ${path} as the admin`, async ({ page }) => {
        await signIn(page);
        await page.goto(path);
        await expect(page).toHaveURL(address);
        await settled(page, heading);
        await expectAccessible(page);
      });
    }
  });
}

// Settings → Appearance: a chosen theme wins over the system's scheme, survives a reload, and Automatic hands back.
test("choosing Default dark overrides a light system, and Automatic follows it again", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/settings");
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  const light = await background();

  await page.getByRole("radio", { name: "Default dark" }).check();
  await expect.poll(background).not.toBe(light);
  await page.reload();
  await expect(page.getByRole("radio", { name: "Default dark" })).toBeChecked();
  await expect.poll(background).not.toBe(light);
  await expect(page.locator("html")).toHaveAttribute("data-scheme", "dark");

  await page.getByRole("radio", { name: "Automatic (system)" }).check();
  await expect.poll(background).toBe(light);
  await expect(page.locator("html")).not.toHaveAttribute("data-scheme");
});

test("the skip link is the first stop and moves focus to the main content", async ({ page }) => {
  await page.goto("/");
  await settled(page, "Overview");
  await page.keyboard.press("Tab");
  const skip = page.getByRole("link", { name: "Skip to content" });
  await expect(skip).toBeFocused();
  await expect(skip).toBeVisible();
  const before = await page.evaluate(() => [location.href, history.length]);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("main")).toBeFocused();
  expect(await page.evaluate(() => [location.href, history.length])).toEqual(before);
});

test("the tab order follows the page and focus is visible", async ({ page }) => {
  await page.goto("/");
  await settled(page, "Overview");
  const nav = page.getByRole("navigation", { name: "Main" });
  await page.keyboard.press("Tab"); // skip link
  await page.keyboard.press("Tab");
  await expect(page.getByRole("banner").getByRole("link", { name: "Cassetta" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(nav.getByRole("link", { name: "Home" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(nav.getByRole("link", { name: "Rewind" })).toBeFocused();
  await page.keyboard.press("Tab");
  const settings = nav.getByRole("link", { name: "Settings" });
  await expect(settings).toBeFocused();
  const outline = await settings.evaluate((el) => {
    const s = getComputedStyle(el);
    return `${s.outlineStyle} ${s.outlineWidth}`;
  });
  expect(outline).toBe("solid 2px");
  await page.keyboard.press("Tab");
  await expect(nav.getByRole("link", { name: "About" })).toBeFocused();
});

test("the admin signs in and out with the keyboard alone", async ({ page }) => {
  await page.goto("/login");
  await settled(page, "Sign in");
  await page.getByLabel("Password").focus();
  await page.keyboard.type(adminPassword);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .focus();
  await page.keyboard.press("Enter");
  await page
    .getByRole("navigation", { name: "Settings sections" })
    .getByRole("link", { name: "Account" })
    .focus();
  await page.keyboard.press("Enter");
  const signOut = page
    .getByRole("region", { name: "Account" })
    .getByRole("button", { name: "Sign out" });
  await signOut.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("region", { name: "Sign in" }).getByLabel("Password")).toBeVisible();
});

test("reduced motion stops the skeleton's animation", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.route(/\/api\/stats\/totals\?/, () => undefined); // never answered: the skeleton stays
  await page.goto("/");
  const pulse = page.locator(".animate-pulse").first();
  await expect(pulse).toBeAttached();
  const duration = await pulse.evaluate((el) => parseFloat(getComputedStyle(el).animationDuration));
  expect(duration).toBeLessThan(0.001);

  await page.emulateMedia({ reducedMotion: "no-preference" });
  const normal = await pulse.evaluate((el) => parseFloat(getComputedStyle(el).animationDuration));
  expect(normal).toBeGreaterThan(0.5);
});

// docs/design.md (Accessibility notes): reduced motion turns off every transition. A tiny duration for every element would
// start one on each that has none otherwise, and WebKit's text would follow a new color scheme about 100 ms late.
test("reduced motion runs no transition when the color scheme changes", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
  await page.goto("/");
  await settled(page, "Overview");
  const text = () => page.evaluate(() => getComputedStyle(document.body).color);
  const light = await text();
  await page.evaluate(() => {
    document.addEventListener("transitionrun", () => {
      document.body.dataset["transitions"] = "ran";
    });
  });
  await page.emulateMedia({ colorScheme: "dark" });
  await expect.poll(text).not.toBe(light);
  // Two frames: a transition's event comes with the frame after it started.
  await page.evaluate(
    () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
  );
  await expect(page.locator("body")).not.toHaveAttribute("data-transitions");
});
