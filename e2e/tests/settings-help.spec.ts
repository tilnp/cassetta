import { expect, type Page } from "@playwright/test";

import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { expectAccessible, settled, signIn } from "./helpers";

// The help of the guest-access settings (docs/design.md, Guest access): the texts and the numbers are in GuestAccessCard.test.tsx;
// here is what only a browser has: the modal, the focus, the layout and the colors.
const HELP = [
  "Overview: calendar periods",
  "Single days",
  "Listening habits",
  "Activity heatmap",
  "Show more (top 25)",
];
const helpButton = (page: Page, about: string) =>
  page.getByRole("button", { name: `Help: ${about}`, exact: true });
const dialog = (page: Page) => page.getByRole("dialog");

async function openSettings(page: Page) {
  await signIn(page);
  await page.goto("/settings/guest-access");
  await expect(page.getByRole("checkbox", { name: "Single days" })).toBeEnabled();
}

async function openHelp(page: Page, about: string) {
  await helpButton(page, about).click();
  await expect(page.getByRole("dialog", { name: about, exact: true })).toBeVisible();
  // While the modal comes in, it moves and holds what is placed by the window, such as a tooltip.
  await dialog(page).evaluate((d) => Promise.all(d.getAnimations().map((a) => a.finished)));
}

const close = (page: Page) => dialog(page).getByRole("button", { name: "Close" }).click();

for (const [size, viewport] of [
  ["desktop", { width: 1280, height: 720 }],
  ["phone", { width: 390, height: 844 }],
] as const) {
  test.describe(size, () => {
    test.use({ viewport });

    for (const about of HELP) {
      test(`axe: the help of ${about}`, async ({ page }) => {
        await page.emulateMedia({ reducedMotion: "reduce" });
        await openSettings(page);
        await openHelp(page, about);
        await expectAccessible(page);
      });
    }
  });
}

test("the keyboard opens the help, moves in a chart and closes it", async ({ page }) => {
  await openSettings(page);
  const button = helpButton(page, "Listening habits");
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(dialog(page)).toBeVisible();
  const clock = dialog(page).getByRole("listbox", { name: "Plays by hour" });
  const selected = clock.getByRole("option", { selected: true });
  await expect(selected).toHaveAccessibleName("20:00 – 21:00: 192 plays");
  await clock.focus();
  await page.keyboard.press("ArrowRight");
  await expect(selected).toHaveAccessibleName("21:00 – 22:00: 164 plays");
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("a click closes the help too, and gives the focus back", async ({ page }) => {
  await openSettings(page);
  await openHelp(page, "Single days");
  await page.mouse.click(5, 5); // beside the modal
  await expect(dialog(page)).toHaveCount(0);
  await expect(helpButton(page, "Single days")).toBeFocused();
  await expect(page.getByRole("checkbox", { name: "Single days" })).not.toBeChecked();
});

test("the heatmap's tooltip is over the modal, and Esc closes it first", async ({ page }) => {
  await openSettings(page);
  await openHelp(page, "Activity heatmap");
  await dialog(page).getByRole("grid").focus();
  const tip = page.getByRole("tooltip");
  await expect(tip).toHaveText("28 Dec 202539 plays");
  // What is in front where the tooltip is; it lets the pointer through, so for this moment it doesn't.
  const inFront = await tip.evaluate((el) => {
    el.style.pointerEvents = "auto";
    const r = el.getBoundingClientRect();
    const top = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
    el.style.pointerEvents = "";
    return el.contains(top);
  });
  expect(inFront).toBe(true);
  await page.keyboard.press("Escape");
  await expect(tip).toHaveCount(0);
  await expect(dialog(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
});

test("nothing in the help is cut, at any width", LAYOUT, async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await openSettings(page);
  const problems: Record<string, string[]> = {};
  for (const about of HELP) {
    await openHelp(page, about);
    // From 768 px the modal is 640 px wide, whatever the window.
    for (let width = 320; width <= 800; width += 16) {
      await page.setViewportSize({ width, height: 900 });
      await settled(page);
      const found = await cutOff(dialog(page));
      const sideways = await dialog(page).evaluate((d) =>
        [d, ...d.querySelectorAll("div")].some(
          (el) => getComputedStyle(el).overflowY === "auto" && el.scrollWidth > el.clientWidth,
        ),
      );
      if (sideways) found.push("the modal scrolls sideways");
      if (found.length > 0) problems[`${about}, ${String(width)} px`] = found;
    }
    await close(page);
  }
  expect(problems).toEqual({});
});

test(
  "the help buttons fit beside their settings on the narrowest phone",
  LAYOUT,
  async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    await openSettings(page);
    await settled(page);
    expect(await cutOff(page.getByRole("region", { name: "Guest access" }))).toEqual([]);
  },
);
