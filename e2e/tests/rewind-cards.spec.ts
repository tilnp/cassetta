import { expect, test, type Page } from "@playwright/test";

import { csrf, signIn } from "./helpers";

// Settings › Rewind (ADR-0033): a card that is switched off is gone for the admin and for guests, on their next load. In a project of its own:
// it changes what every Rewind has, and puts it back. How the settings look is in rewind-settings.spec.ts.
const region = (page: Page, name: string) => page.getByRole("region", { name, exact: true });

// cardsOf are the cards of 2023 as the server answers this page's viewer.
async function cardsOf(page: Page) {
  const answer = await page.request.get("/api/rewind/2023");
  expect(answer.status()).toBe(200);
  return Object.keys((await answer.json()) as object);
}

test.describe.configure({ mode: "serial" });

test.afterAll(async ({ browser }) => {
  const page = await browser.newPage();
  await signIn(page);
  const r = await page.request.put("/api/settings/rewind-cards", {
    headers: csrf,
    data: { off: [] },
  });
  expect(r.status()).toBe(200);
  await page.close();
});

test("a card that is switched off is gone for the admin and for a guest, and comes back", async ({
  browser,
  page: admin,
}) => {
  const context = await browser.newContext();
  const guest = await context.newPage();
  await signIn(admin);
  for (const page of [admin, guest]) {
    await page.goto("/rewind/2023");
    await expect(region(page, "Top artists")).toBeVisible();
    await expect(region(page, "Longest session")).toBeVisible();
  }

  // Inside the app, without loading the page again: what was read before must not come back.
  const open = async (link: string) => {
    await admin.getByRole("navigation", { name: "Main" }).getByRole("link", { name: link }).click();
  };
  const settings = admin.getByRole("navigation", { name: "Settings sections" });
  await open("Settings");
  await settings.getByRole("link", { name: "Rewind", exact: true }).click();
  await admin.getByRole("checkbox", { name: "Top artists" }).uncheck();
  await admin.getByRole("checkbox", { name: "Longest session" }).uncheck();
  await admin.getByRole("button", { name: "Save cards" }).click();
  await expect(admin.getByText("Cards saved.")).toBeVisible();
  await open("Rewind");
  await admin.getByRole("main").getByRole("link", { name: "2023", exact: true }).click();
  await guest.reload();
  for (const page of [admin, guest]) {
    await expect(region(page, "In numbers")).toBeVisible();
    await expect(region(page, "Top tracks")).toBeVisible();
    await expect(region(page, "Top artists")).toHaveCount(0);
    await expect(region(page, "Longest session")).toHaveCount(0);
    // Nothing on the page says that a card is off, or leads to where it is chosen.
    await expect(page.getByRole("main")).not.toContainText(/switched off|turned off|settings/i);
    await expect(page.getByRole("main").locator("a[href*=settings]")).toHaveCount(0);
    const cards = await cardsOf(page);
    expect(cards).toContain("topTracks");
    expect(cards).not.toContain("topArtists");
    expect(cards).not.toContain("session");
  }

  await admin.goto("/settings/rewind");
  await expect(admin.getByRole("checkbox", { name: "Top artists" })).not.toBeChecked();
  await expect(admin.getByRole("checkbox", { name: "Top tracks" })).toBeChecked();
  await admin.getByRole("checkbox", { name: "Top artists" }).check();
  await admin.getByRole("button", { name: "Save cards" }).click();
  await expect(admin.getByText("Cards saved.")).toBeVisible();
  await guest.reload();
  await expect(region(guest, "Top artists")).toBeVisible();
  await expect(region(guest, "Longest session")).toHaveCount(0);
  await context.close();
});

test("a guest can't choose the cards", async ({ page }) => {
  const r = await page.request.put("/api/settings/rewind-cards", {
    headers: csrf,
    data: { off: ["topTracks"] },
  });
  expect(r.status()).toBe(401);
  expect(await cardsOf(page)).toContain("topTracks");
});
