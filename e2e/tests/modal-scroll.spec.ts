import { expect, type Page } from "@playwright/test";

import { test } from "./fixtures";
import { dialog } from "./help";
import {
  body,
  bodyAt,
  bodyScroll,
  DESKTOP,
  LONG,
  openScrolled,
  OTHERS,
  PHONE,
  SHORT,
  still,
  wheelAt,
} from "./modal";

// docs/design.md (Modals), #153: while a modal is open only the modal scrolls, and the page behind keeps its position.

// middle is the middle of the modal's header or scrolling part.
async function middle(page: Page, part: "header" | "body"): Promise<[number, number]> {
  const of = part === "body" ? body(page) : dialog(page).getByRole("heading").first();
  const box = await of.boundingBox();
  if (!box) throw new Error("no box");
  return [box.x + box.width / 2, box.y + box.height / 2];
}

for (const [size, viewport] of [
  ["desktop", DESKTOP],
  ["phone", PHONE],
] as const) {
  test.describe(size, () => {
    test.use({ viewport });

    for (const [length, modal] of [
      ["long", LONG],
      ["short", SHORT],
    ] as const) {
      test(`the wheel never moves the page behind a ${length} modal`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const { end } = await bodyScroll(page);
        if (length === "long") expect(end).toBeGreaterThan(50);
        else expect(end).toBe(0);
        for (const by of [300, -300]) {
          await wheelAt(page, 5, 5, by); // the scrim
          expect(await still(page), `the scrim, ${String(by)}`).toBe(y);
          await wheelAt(page, ...(await middle(page, "header")), by);
          expect(await still(page), `the header, ${String(by)}`).toBe(y);
        }
        const [x, inside] = await middle(page, "body");
        // On past both ends: the first turn reaches the end, the next ones have nothing left to scroll.
        for (const by of [3000, 300, 300, -3000, -300, -300]) {
          await wheelAt(page, x, inside, by);
          await expect.poll(() => bodyAt(page)).toBe(by > 0 && end > 0 ? "end" : "top");
          expect(await still(page), `the body, ${String(by)}`).toBe(y);
        }
      });

      test(`no key moves the page behind a ${length} modal`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const keys = ["PageDown", "ArrowDown", "End", "PageUp", "ArrowUp", "Home"];
        for (const key of keys) {
          await page.keyboard.press(key);
          expect(await still(page), `${key} on Close`).toBe(y);
        }
        // With the focus on no control, Space scrolls too.
        await dialog(page).getByRole("heading").first().click();
        for (const key of ["Space", "Shift+Space", ...keys]) {
          await page.keyboard.press(key);
          expect(await still(page), key).toBe(y);
        }
        await expect(dialog(page)).toBeVisible();
      });
    }

    for (const modal of OTHERS) {
      test(`${modal.name}, from ${modal.path}: the page stays`, async ({ page }) => {
        const y = await openScrolled(page, modal);
        const [x, inside] = await middle(page, "body");
        await wheelAt(page, x, inside, 5000);
        await still(page);
        await wheelAt(page, x, inside, 500); // the body is at its end
        expect(await still(page), "wheel").toBe(y);
        await page.keyboard.press("End");
        expect(await still(page), "End").toBe(y);
      });
    }
  });
}
