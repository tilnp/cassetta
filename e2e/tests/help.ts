import { expect, type Page } from "@playwright/test";

import { cutOff } from "./cut";
import { settled } from "./helpers";

// The help buttons of the settings (docs/design.md, Help button), for the specs of the guest access and of Rewind's cards.

export const dialog = (page: Page) => page.getByRole("dialog");

export const helpButton = (page: Page, about: string) =>
  page.getByRole("button", { name: `Help: ${about}`, exact: true });

// helpOpened waits for the modal: while it comes in, it moves and holds what is placed by the window, such as a tooltip.
export async function helpOpened(page: Page, about: string) {
  await expect(page.getByRole("dialog", { name: about, exact: true })).toBeVisible();
  await dialog(page).evaluate((d) => Promise.all(d.getAnimations().map((a) => a.finished)));
}

export async function openHelp(page: Page, about: string) {
  await helpButton(page, about).click();
  await helpOpened(page, about);
}

// cutInHelp is what of the open help can't be read, by the window's width. From 768 px the modal is 640 px wide, whatever the window.
export async function cutInHelp(page: Page, step = 16): Promise<Record<string, string[]>> {
  const problems: Record<string, string[]> = {};
  for (let width = 320; width <= 800; width += step) {
    await page.setViewportSize({ width, height: 900 });
    await settled(page);
    const found = await cutOff(dialog(page));
    const sideways = await dialog(page).evaluate((d) =>
      [d, ...d.querySelectorAll("div")].some(
        (el) => getComputedStyle(el).overflowY === "auto" && el.scrollWidth > el.clientWidth,
      ),
    );
    if (sideways) found.push("the modal scrolls sideways");
    if (found.length > 0) problems[width] = found;
  }
  return problems;
}
