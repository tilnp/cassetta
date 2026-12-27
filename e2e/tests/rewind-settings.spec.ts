import { expect, type Page } from "@playwright/test";

import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { settled, signIn } from "./helpers";

// Settings › Rewind as only a browser shows it (docs/design.md, Settings): the texts are in RewindCardsCard.test.tsx, what a choice does in
// rewind-cards.spec.ts, axe in a11y.spec.ts. Nothing here saves.
async function openSettings(page: Page) {
  await signIn(page);
  await page.goto("/settings/rewind");
  await expect(page.getByRole("checkbox", { name: "Top artists" })).toBeEnabled();
}

test("nothing in the cards of Rewind is cut, at any width", LAYOUT, async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await openSettings(page);
  const problems: Record<string, string[]> = {};
  for (let width = 320; width <= 1280; width += 32) {
    await page.setViewportSize({ width, height: 900 });
    await settled(page);
    const found = await cutOff(page.locator("[data-geometry=settings-rewind]"));
    if (found.length > 0) problems[width] = found;
  }
  expect(problems).toEqual({});
});

test("the periods are no part of the keyboard's way through the cards", async ({ page }) => {
  await openSettings(page);
  await page.getByRole("checkbox", { name: "Weekdays" }).focus();
  const seen: string[] = [];
  for (let i = 0; i < 4; i++) {
    await page.keyboard.press("Tab");
    seen.push(
      await page.evaluate(() => {
        const el = document.activeElement;
        const row = el?.closest("[data-row]")?.getAttribute("data-row") ?? "";
        return `${row} ${el?.tagName ?? ""}`;
      }),
    );
  }
  expect(seen.filter((s) => s.endsWith(" LI") || s.endsWith(" UL"))).toEqual([]);
  expect(seen).toContain("topDays INPUT");
});
