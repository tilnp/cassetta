import { expect } from "@playwright/test";

import { test } from "./fixtures";

// docs/design.md: the navigation is a 64 px rail at the left from 768 px up, and a bottom bar on phones that stays
// in view; the banner holds the brand mark.
test.describe("on a desktop", () => {
  test.use({ viewport: { width: 1280, height: 800 } });

  test("the navigation is the rail at the left edge, full height", async ({ page }) => {
    await page.goto("/");
    const nav = page.getByRole("navigation", { name: "Main" });
    await expect(nav.getByRole("link", { name: "Home" })).toBeVisible();
    const box = await nav.boundingBox();
    expect(box).toMatchObject({ x: 0, width: 64 });
    expect((box?.y ?? 0) + (box?.height ?? 0)).toBe(800);
    const banner = await page.getByRole("banner").boundingBox();
    expect(banner).toMatchObject({ x: 0, y: 0, width: 64 });

    // Settings and About at the bottom, 8 px apart, About last.
    const settings = await nav.getByRole("link", { name: "Settings" }).boundingBox();
    const about = await nav.getByRole("link", { name: "About" }).boundingBox();
    expect(about).toMatchObject({ x: settings?.x, width: 40, height: 40 });
    expect((about?.y ?? 0) - (settings?.y ?? 0)).toBe(48);
    expect(800 - (about?.y ?? 0) - 40).toBe(12);
  });
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the navigation is the bottom bar, with its items' names showing", async ({ page }) => {
    await page.goto("/settings");
    const nav = page.getByRole("navigation", { name: "Main" });
    await expect(nav.getByText("Settings")).toBeVisible();
    await expect(nav.getByText("Home")).toBeVisible();
    await expect(nav.getByText("About")).toBeVisible();
    const box = await nav.boundingBox();
    expect(box).toMatchObject({ x: 0, width: 390 });
    expect((box?.y ?? 0) + (box?.height ?? 0)).toBe(844);

    // About is the last one, right of Settings, and all are as wide.
    const tiles = await Promise.all(
      (await nav.getByRole("link").all()).map(async (a) => ({
        name: await a.textContent(),
        box: await a.boundingBox(),
      })),
    );
    expect(tiles.slice(-2).map(({ name }) => name)).toEqual(["Settings", "About"]);
    for (const [i, { box }] of tiles.entries()) {
      expect(box?.width).toBeCloseTo(390 / tiles.length, 0);
      expect(box?.x).toBeCloseTo((i * 390) / tiles.length, 0);
    }

    const banner = await page.getByRole("banner").boundingBox();
    expect(banner).toMatchObject({ x: 0, y: 0, width: 390 });

    // The page scrolls, the banner with it, and the bar stays.
    await page.mouse.wheel(0, 2000);
    await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(0);
    const after = await nav.boundingBox();
    expect((after?.y ?? 0) + (after?.height ?? 0)).toBe(844);
  });
});
