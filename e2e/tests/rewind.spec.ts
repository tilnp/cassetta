import { expect, test, type Page } from "@playwright/test";

import { signIn } from "./helpers";

// Rewind (docs/design.md, ADR-0033/0034). The imported export has 3 listens of "E2E Artist" on Tuesday 14 November 2023, so 2023,
// November 2023 and week 46 have cards.

async function opened(page: Page, title: string) {
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
  await expect(page.locator("[data-entrance]")).toBeVisible();
}

// entrance is each card's animation: its name, delay and length.
const entrance = (page: Page) =>
  page.locator("[data-entrance] > *").evaluateAll((cards) =>
    cards.map((card) => {
      const s = getComputedStyle(card);
      return { name: s.animationName, delay: s.animationDelay };
    }),
  );

test("the cards come in one after another, and at once under reduced motion", async ({ page }) => {
  await signIn(page);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/rewind/2023");
  await opened(page, "2023");
  const cards = await entrance(page);
  expect(cards.length).toBeGreaterThan(3);
  expect(cards.slice(0, 3)).toEqual([
    { name: "rise-in", delay: "0s" },
    { name: "rise-in", delay: "0.03s" },
    { name: "rise-in", delay: "0.06s" },
  ]);

  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.reload();
  await opened(page, "2023");
  expect(new Set((await entrance(page)).map((c) => c.name))).toEqual(new Set(["none"]));
  expect(await page.evaluate(() => document.getAnimations().length)).toBe(0);
});
