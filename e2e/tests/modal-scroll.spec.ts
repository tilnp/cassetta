import { expect, type Page } from "@playwright/test";

import { test } from "./fixtures";
import { dialog } from "./help";
import { signIn } from "./helpers";
import {
  body,
  bodyAt,
  bodyScroll,
  clickOpener,
  DESKTOP,
  fakeCharts,
  lengthen,
  LONG,
  opener,
  openPage,
  openScrolled,
  OTHERS,
  PHONE,
  RESTORE,
  scrollY,
  SHORT,
  still,
  TOP_ARTISTS,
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

// expectScrolls says that the page scrolls again.
async function expectScrolls(page: Page, by = 300) {
  const y = await scrollY(page);
  await wheelAt(page, 200, 300, by);
  await expect.poll(() => scrollY(page)).not.toBe(y);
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
        // The scrollbar takes up no space here, as on phones and most Macs, so none is kept free.
        expect(
          await page.evaluate(() => getComputedStyle(document.documentElement).paddingRight),
        ).toBe("0px");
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

    // The opener is partly above the window, so giving it the focus back would scroll to it.
    const CUT = -8;

    for (const modal of [LONG, RESTORE, TOP_ARTISTS]) {
      test(`${modal.name}: the page is where it was after closing`, async ({ page }) => {
        const y = await openScrolled(page, modal, CUT);
        const ways: Record<string, () => Promise<void>> = {};
        ways["Esc"] = () => page.keyboard.press("Escape");
        ways["Close"] = () => dialog(page).getByRole("button", { name: "Close" }).click();
        // On a phone the top 25 fills the screen: there is no scrim to click.
        if (!(size === "phone" && modal === TOP_ARTISTS))
          ways["the scrim"] = () => page.mouse.click(5, 5);
        if (modal === TOP_ARTISTS)
          ways["back"] = async () => {
            await page.goBack();
          };
        for (const [way, close] of Object.entries(ways)) {
          if ((await dialog(page).count()) === 0) await clickOpener(page, modal);
          await close();
          await expect(dialog(page), way).toHaveCount(0);
          await expect(opener(page, modal), way).toBeFocused();
          expect(await still(page), way).toBe(y);
        }
        await expectScrolls(page);
      });
    }

    test("the top 25 opened by its address: the page stays when it closes", async ({ page }) => {
      await signIn(page);
      await fakeCharts(page);
      await page.goto("/?timeframe=all-time&top=artists");
      await expect(dialog(page).getByRole("listitem")).toHaveCount(25);
      await lengthen(page);
      expect(await scrollY(page)).toBe(0);
      await wheelAt(page, 100, 5);
      expect(await still(page)).toBe(0);
      // As after a reload further down, where Show more is out of view.
      const y = await page.evaluate(() => {
        window.scrollTo(0, document.documentElement.scrollHeight);
        return window.scrollY;
      });
      await page.keyboard.press("Escape");
      await expect(dialog(page)).toHaveCount(0);
      await expect(opener(page, TOP_ARTISTS)).toBeFocused();
      expect(await still(page)).toBe(y);
      await expectScrolls(page, -300);
    });

    test("leaving the page with a modal open leaves nothing locked", async ({ page }) => {
      await openPage(page, SHORT);
      await page.goto("/settings/rewind");
      await page
        .getByRole("navigation", { name: "Settings sections" })
        .getByRole("link", { name: "Guest access" })
        .click();
      await opener(page, SHORT).click();
      await expect(dialog(page)).toBeVisible();
      await page.goBack();
      await expect(page).toHaveURL(/\/settings\/rewind$/);
      await expect(dialog(page)).toHaveCount(0);
      await lengthen(page);
      await expectScrolls(page);
    });

    test("closing and reopening at once: locked while open, free afterwards", async ({ page }) => {
      const y = await openScrolled(page, SHORT);
      for (let i = 0; i < 3; i++) {
        await page.keyboard.press("Escape");
        await page.keyboard.press("Enter"); // on the opener, which has the focus again
      }
      await expect(dialog(page)).toBeVisible();
      await wheelAt(page, 5, 5);
      expect(await still(page)).toBe(y);
      await page.keyboard.press("Escape");
      await expect(dialog(page)).toHaveCount(0);
      expect(await still(page)).toBe(y);
      await expectScrolls(page);
    });
  });
}
