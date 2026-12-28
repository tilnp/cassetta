import { expect, type Page } from "@playwright/test";

import { CARD_GROUPS, CARD_NAMES } from "../../web/src/features/settings/rewindCards.ts";
import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { cutInHelp, dialog, helpButton, helpOpened, openHelp } from "./help";
import { expectAccessible, settled, signIn } from "./helpers";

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

// The help of each card has the card itself with made-up numbers: which one, and that no id is there twice, is in cardExamples.test.tsx.
test.describe("the cards' help", () => {
  const GROUPS = CARD_GROUPS.map((g) => g.name);

  // cardsIn are the cards of a group that have a help.
  async function cardsIn(page: Page, group: string): Promise<string[]> {
    const buttons = page.getByRole("group", { name: group }).getByRole("button", { name: "Help:" });
    const names = await buttons.evaluateAll((all) => all.map((b) => b.getAttribute("aria-label")));
    expect(names.length).toBeGreaterThan(2);
    return names.map((n) => (n ?? "").replace("Help: ", ""));
  }

  async function closeHelp(page: Page) {
    await page.keyboard.press("Escape");
    await expect(dialog(page)).toHaveCount(0);
  }

  for (const group of GROUPS) {
    for (const [size, viewport] of [
      ["desktop", { width: 1280, height: 720 }],
      ["phone", { width: 390, height: 844 }],
    ] as const) {
      test(`axe: ${group}, ${size}`, async ({ page }) => {
        test.slow(); // up to eight helps, each in light and dark
        await page.setViewportSize(viewport);
        await page.emulateMedia({ reducedMotion: "reduce" });
        await openSettings(page);
        for (const card of await cardsIn(page, group)) {
          await openHelp(page, card);
          await expectAccessible(page);
          await closeHelp(page);
        }
      });
    }
  }

  // One test for each card, so that each has a time limit of its own (#174). They are made from the list the page is built from;
  // the first test fails when the helps on the page are not those of the list.
  test("the helps are those of the list's cards", async ({ page }) => {
    await openSettings(page);
    const buttons = page.getByRole("button", { name: "Help:" });
    const labels = await buttons.evaluateAll((all) => all.map((b) => b.getAttribute("aria-label")));
    expect(labels).toEqual(
      CARD_GROUPS.flatMap((g) => g.cards.map((c) => `Help: ${CARD_NAMES[c]}`)),
    );
  });

  for (const group of CARD_GROUPS) {
    for (const card of group.cards.map((c) => CARD_NAMES[c])) {
      test(`nothing is cut, at any width: ${group.name}: ${card}`, LAYOUT, async ({ page }) => {
        await page.emulateMedia({ reducedMotion: "reduce" });
        await openSettings(page);
        await openHelp(page, card);
        expect(await cutInHelp(page, 32)).toEqual({});
      });
    }
  }

  test("a click opens it and gives the focus back, without a request and without a choice", async ({
    page,
  }) => {
    await openSettings(page);
    await settled(page);
    const asked: string[] = [];
    page.on("request", (r) => asked.push(r.url()));
    for (const group of GROUPS)
      for (const card of await cardsIn(page, group)) {
        await openHelp(page, card);
        await page.mouse.click(5, 5); // beside the modal
        await expect(dialog(page)).toHaveCount(0);
        await expect(helpButton(page, card)).toBeFocused();
        await expect(page.getByRole("checkbox", { name: card, exact: true })).toBeChecked();
      }
    expect(asked).toEqual([]);
  });

  test("the keyboard opens it, moves in a chart and closes it", async ({ page }) => {
    await openSettings(page);
    await page.getByRole("checkbox", { name: "Weekdays" }).focus();
    await page.keyboard.press("Tab");
    await expect(helpButton(page, "Weekdays")).toBeFocused();
    await page.keyboard.press("Enter");
    await helpOpened(page, "Weekdays");
    const days = dialog(page).getByRole("listbox");
    await days.focus();
    const selected = days.getByRole("option", { selected: true });
    const busiest = (await selected.getAttribute("aria-label")) ?? "";
    await page.keyboard.press("ArrowLeft");
    await expect(selected).not.toHaveAccessibleName(busiest);
    await closeHelp(page);
    await expect(helpButton(page, "Weekdays")).toBeFocused();
  });

  test.describe("on a touch screen", () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

    test("a tap opens and closes it", async ({ page }) => {
      await openSettings(page);
      await helpButton(page, "Top artists").tap();
      await helpOpened(page, "Top artists");
      await dialog(page).getByRole("button", { name: "Close" }).tap();
      await expect(dialog(page)).toHaveCount(0);
      await expect(page.getByRole("checkbox", { name: "Top artists" })).toBeChecked();
    });
  });
});
