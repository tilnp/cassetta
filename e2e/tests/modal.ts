import { expect, type Page } from "@playwright/test";

import { fakeArtists, fakeReleases, fakeTracks } from "./charts";
import { dialog, helpOpened } from "./help";
import { signIn } from "./helpers";

// The modals of docs/design.md (Modals), for the specs of what scrolls while one is open.

export interface Modal {
  name: string; // of the dialog
  path: string;
  opener: string; // the button that opens it
}

const guestHelp = (name: string): Modal => ({
  name,
  path: "/settings/guest-access",
  opener: `Help: ${name}`,
});
const topList = (kind: string): Modal => ({
  name: `Top ${kind} All time`,
  path: "/?timeframe=all-time",
  opener: `Show more top ${kind}`,
});

export const LONG = guestHelp("Single days");
export const SHORT = guestHelp("Show more (top 25)");
export const TOP_ARTISTS = topList("artists");
export const RESTORE: Modal = {
  name: "Restore a backup",
  path: "/settings/data",
  opener: "Restore a backup…",
};
export const OTHERS: Modal[] = [
  TOP_ARTISTS,
  topList("albums"),
  topList("tracks"),
  guestHelp("Listening habits"),
  guestHelp("Activity heatmap"),
  guestHelp("Overview: calendar periods"),
  { name: "Top artists", path: "/settings/rewind", opener: "Help: Top artists" },
  RESTORE,
];

// Windows so short that LONG scrolls in both: a small laptop's, and an iPhone's with Safari's bars.
export const DESKTOP = { width: 1280, height: 600 };
export const PHONE = { width: 390, height: 664 };

export const scrollY = (page: Page) => page.evaluate(() => window.scrollY);

export const opener = (page: Page, modal: Modal) =>
  page.getByRole("button", { name: modal.opener, exact: true });

// fakeCharts gives the top lists 60 entries each.
export async function fakeCharts(page: Page) {
  await page.route(/\/api\/stats\/top-artists\?/, fakeArtists);
  await page.route(/\/api\/stats\/top-releases\?/, fakeReleases);
  await page.route(/\/api\/stats\/top-tracks\?/, fakeTracks);
}

// lengthen makes the page longer than any window, whatever it holds.
export const lengthen = (page: Page) =>
  page.locator("main").evaluate((main) => {
    main.style.paddingBottom = "2000px";
  });

// openPage opens the modal's page, made long unless told not to.
export async function openPage(page: Page, modal: Modal, long = true) {
  await signIn(page);
  await fakeCharts(page);
  await page.goto(modal.path);
  await expect(opener(page, modal)).toBeEnabled();
  if (long) await lengthen(page);
}

// openScrolled opens the modal from a page scrolled so that the opener is at `at` px from the window's top, and gives the
// page's position.
export async function openScrolled(page: Page, modal: Modal, at = 200): Promise<number> {
  await openPage(page, modal);
  await opener(page, modal).evaluate((el, at) => {
    const main = document.querySelector("main");
    if (main) main.style.paddingTop = "600px"; // so there is something to scroll above it too
    window.scrollTo(0, window.scrollY + el.getBoundingClientRect().y - at);
  }, at);
  const y = await scrollY(page);
  expect(y).toBeGreaterThan(100);
  await clickOpener(page, modal);
  expect(await scrollY(page)).toBe(y);
  return y;
}

// clickOpener clicks where the opener is: a locator's click may scroll the page first.
export async function clickOpener(page: Page, modal: Modal) {
  const box = await opener(page, modal).boundingBox();
  if (!box) throw new Error("no opener");
  const top = Math.max(box.y, 0);
  await page.mouse.click(box.x + box.width / 2, (top + box.y + box.height) / 2);
  await helpOpened(page, modal.name);
  if (modal.opener.startsWith("Show more top"))
    await expect(dialog(page).getByRole("listitem")).toHaveCount(25);
}

// body is the modal's scrolling part.
export const body = (page: Page) => dialog(page).locator(".overflow-y-auto").first();

export const bodyScroll = (page: Page) =>
  body(page).evaluate((el) => ({ top: el.scrollTop, end: el.scrollHeight - el.clientHeight }));

// bodyAt says whether the body is at its top or its end. Firefox scrolls to fractions of a pixel, its heights are whole.
export async function bodyAt(page: Page): Promise<string> {
  const { top, end } = await bodyScroll(page);
  if (top === 0) return "top";
  return end - top < 1 ? "end" : `${String(top)} of ${String(end)}`;
}

// still waits as long as a wheel or a key takes to start scrolling, in every browser, and then says where the page is.
export async function still(page: Page): Promise<number> {
  await page.waitForTimeout(150);
  return scrollY(page);
}

// wheelAt turns the wheel over a point.
export async function wheelAt(page: Page, x: number, y: number, by = 400) {
  await page.mouse.move(x, y);
  await page.mouse.wheel(0, by);
}
