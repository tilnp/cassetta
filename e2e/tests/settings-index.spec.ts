import { expect, type Page } from "@playwright/test";

import { adminPassword } from "../playwright.config";
import { LAYOUT, test } from "./fixtures";
import { pressShortcut, shortcuts, signIn } from "./helpers";

// docs/design.md (Settings): the admin's sections are pages of their own, the index on the left linking them; a page
// scrolls only when its own content is taller than the window.
test.use({ viewport: { width: 1280, height: 700 } });

const PAGES = [
  "appearance",
  "account",
  "sync",
  "schedule",
  "timezone",
  "guest-access",
  "rewind",
  "cover-art",
  "data",
];

// contentHeight is how tall the page's own content is: main's last part and main's bottom padding (no footer).
function contentHeight(page: Page): Promise<number> {
  return page.evaluate(() => {
    const main = document.querySelector("main");
    const last = main?.querySelector("[data-page]")?.lastElementChild;
    if (!main || !last) throw new Error("no page");
    return (
      last.getBoundingClientRect().bottom +
      window.scrollY +
      parseFloat(getComputedStyle(main).paddingBottom)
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
  test(`the ${section} page scrolls only by its own content`, LAYOUT, async ({ page }) => {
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

// Not Appearance: its list of themes is about as tall as this window, and grows with one's own.
test("a short page doesn't scroll", LAYOUT, async ({ page }) => {
  await signIn(page);
  for (const section of ["schedule", "timezone"]) {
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

// tabRoom is each tab link's place in the row's visible box: "in" (fully inside), "part" or "out".
function tabRoom(page: Page): Promise<Record<string, "in" | "part" | "out">> {
  return page.getByRole("navigation", { name: "Settings sections" }).evaluate((nav) => {
    const row = nav.querySelector("ul")?.getBoundingClientRect();
    if (!row) throw new Error("no row");
    return Object.fromEntries(
      [...nav.querySelectorAll("a")].map((a) => {
        const r = a.getBoundingClientRect();
        const place =
          r.left >= row.left - 0.5 && r.right <= row.right + 0.5
            ? "in"
            : r.right > row.left && r.left < row.right
              ? "part"
              : "out";
        return [a.textContent ?? "", place];
      }),
    );
  });
}

// docs/design.md (Settings): on a phone the tabs are a row that scrolls sideways; the chosen tab, by a tap or by its
// address, is scrolled fully into the row.
test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("a tab partly out of the row is fully in it once chosen", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.goto("/settings/appearance");
    const index = page.getByRole("navigation", { name: "Settings sections" });
    await expect(index).toBeVisible();
    const before = await tabRoom(page);
    const partly = Object.entries(before).find(([, place]) => place === "part")?.[0];
    if (!partly) throw new Error(`no tab partly out of the row: ${JSON.stringify(before)}`);
    // A tap at the visible part, as a finger would (a locator's click scrolls it into view first).
    const link = index.getByRole("link", { name: partly, exact: true });
    const at = await link.evaluate((a) => {
      const r = a.getBoundingClientRect();
      const row = a.closest("ul")?.getBoundingClientRect();
      if (!row) throw new Error("no row");
      const left = Math.max(r.left, row.left);
      const right = Math.min(r.right, row.right);
      return { x: (left + right) / 2, y: r.top + r.height / 2 };
    });
    await page.mouse.click(at.x, at.y);
    await expect(page).toHaveURL(
      new RegExp(`/settings/${partly.toLowerCase().replace(" ", "-")}$`),
    );
    await expect.poll(async () => (await tabRoom(page))[partly]).toBe("in");
  });

  for (const width of [320, 390])
    test(`the arrow keys bring every tab into the row, ${width} px`, LAYOUT, async ({ page }) => {
      await page.setViewportSize({ width, height: 844 });
      await signIn(page);
      await page.goto("/settings/appearance");
      await shortcuts(page);
      const index = page.getByRole("navigation", { name: "Settings sections" });
      const names = await index.getByRole("link").allTextContents();
      expect(names).toHaveLength(PAGES.length);
      const steps = [
        ["settings.next", names.slice(1)],
        ["settings.previous", names.slice(0, -1).reverse()],
      ] as const;
      for (const [id, there] of steps)
        for (const name of there) {
          await pressShortcut(page, id);
          const link = index.getByRole("link", { name, exact: true });
          await expect(link).toHaveAttribute("aria-current", "page");
          await expect(link).toBeFocused();
          await expect.poll(async () => (await tabRoom(page))[name]).toBe("in");
        }
    });

  test("a page opened by its address shows its tab in the row", LAYOUT, async ({ page }) => {
    await signIn(page);
    await page.goto("/settings/data");
    await expect(page.getByRole("region", { name: "Data" })).toBeVisible();
    await expect.poll(async () => (await tabRoom(page))["Data"]).toBe("in");
    // The page itself doesn't scroll for it.
    expect(await page.evaluate(() => window.scrollY)).toBe(0);
  });
});
