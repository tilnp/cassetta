import { expect, test, type Page } from "@playwright/test";

import { adminPassword } from "../playwright.config";
import { signIn } from "./helpers";

// docs/design.md (Settings): the admin's sections are pages of their own, the index on the left linking them; a page
// scrolls only when its own content is taller than the window.
test.use({ viewport: { width: 1280, height: 700 } });

const PAGES = ["appearance", "account", "sync", "schedule", "timezone", "guest-access", "data"];

// contentHeight is how tall the page's own content is: main's last part, main's bottom padding and the footer.
function contentHeight(page: Page): Promise<number> {
  return page.evaluate(() => {
    const main = document.querySelector("main");
    const last = main?.querySelector("[data-page]")?.lastElementChild;
    const footer = document.querySelector("footer");
    if (!main || !last || !footer) throw new Error("no page");
    return (
      last.getBoundingClientRect().bottom +
      window.scrollY +
      parseFloat(getComputedStyle(main).paddingBottom) +
      footer.getBoundingClientRect().height
    );
  });
}

test("the settings index links the pages and marks the current one", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings");
  await expect(page).toHaveURL(/\/settings\/appearance$/);
  const index = page.getByRole("navigation", { name: "Settings sections" });
  await expect(index.getByRole("link", { name: "Appearance" })).toHaveAttribute(
    "aria-current",
    "page",
  );

  await index.getByRole("link", { name: "Account", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\/account$/);
  await expect(page.getByRole("region", { name: "ListenBrainz account" })).toContainText(
    "e2e_listener",
  );
  await expect(page).toHaveTitle("Account · Settings · Cassetta");
  await expect(index.getByRole("link", { name: "Account", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(index.getByRole("link", { name: "Appearance" })).not.toHaveAttribute("aria-current");
  await expect(page.getByRole("region", { name: "Appearance" })).toHaveCount(0);
  const box = await index.boundingBox();
  expect(box?.y ?? -1).toBeGreaterThanOrEqual(0);
  expect(box?.y ?? 1000).toBeLessThan(100);
});

test("an old link lands on its page", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings#sync");
  await expect(page).toHaveURL(/\/settings\/sync$/);
  await expect(page.getByRole("region", { name: "Sync with ListenBrainz" })).toBeVisible();
});

for (const section of PAGES) {
  test(`the ${section} page scrolls only by its own content`, async ({ page }) => {
    await signIn(page);
    await page.goto(`/settings/${section}`);
    await expect(
      page.getByRole("status").filter({ hasText: /^Loading |Checking your session/ }),
    ).toHaveCount(0);
    const height = await contentHeight(page);
    const scroll = await page.evaluate(() => document.documentElement.scrollHeight);
    expect(Math.abs(scroll - Math.max(700, height))).toBeLessThanOrEqual(1);
  });
}

test("a short page doesn't scroll", async ({ page }) => {
  await signIn(page);
  for (const section of ["appearance", "schedule", "account"]) {
    await page.goto(`/settings/${section}`);
    await expect(page.getByRole("navigation", { name: "Settings sections" })).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollHeight), section).toBe(700);
  }
});

// docs/design.md (Settings): a guest gets the same tabbed layout, with Appearance and Sign in.
test("a guest's tabs are Appearance and Sign in", async ({ page }) => {
  await page.goto("/settings");
  await expect(page).toHaveURL(/\/settings\/appearance$/);
  const index = page.getByRole("navigation", { name: "Settings sections" });
  await expect(index.getByRole("link")).toHaveText(["Appearance", "Sign in"]);
  await index.getByRole("link", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/settings\/sign-in$/);
  await expect(page.getByRole("region", { name: "Sign in" }).getByLabel("Password")).toBeVisible();
});

test("a guest at an admin page signs in on Sign in and comes back to it", async ({ page }) => {
  let settingsAsked = false;
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/api/settings") settingsAsked = true;
  });
  await page.goto("/settings/sync");
  await expect(page).toHaveURL(/\/settings\/sign-in\?next=%2Fsettings%2Fsync$/);
  expect(settingsAsked).toBe(false);
  const tab = page.getByRole("region", { name: "Sign in" });
  await tab.getByLabel("Password").fill(adminPassword);
  await tab.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/settings\/sync$/);
  await expect(page.getByRole("region", { name: "Sync with ListenBrainz" })).toBeVisible();
});
