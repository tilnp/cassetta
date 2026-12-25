import { rmSync } from "node:fs";
import { join } from "node:path";

import { expect, test, type Locator, type Page } from "@playwright/test";

import { caaBaseURL } from "../playwright.config";
import { expectAccessible, signIn } from "./helpers";

// Runs in its own project after the import (3 listens, whose album has a cover in the fake Cover Art Archive): it takes the
// archive down and switches covers off, and puts both back (ADR-0022).

const overview = "/?timeframe=all-time";
// list is a top list's card. Not getByRole("region"): in Playwright's Firefox (159.0) a page crashes (signal 11) when much
// script runs after it, as axe does; that has nothing to do with covers.
const list = (page: Page, kind: "artists" | "albums" | "tracks") =>
  page.locator(`[data-geometry='top-${kind}']`);

async function archive(state: "up" | "down"): Promise<void> {
  expect((await fetch(`${caaBaseURL}/e2e/${state}`, { method: "PUT" })).status).toBe(200);
}

// requests is how many covers the fake archive was asked for.
async function requests(): Promise<number> {
  return Number(await (await fetch(`${caaBaseURL}/e2e/requests`)).text());
}

// forgetCovers deletes the server's stored covers, as an admin may at any time.
function forgetCovers(): void {
  const dir = process.env["E2E_DATA_DIR"];
  if (!dir) throw new Error("no data directory");
  rmSync(join(dir, "cache", "art"), { recursive: true, force: true });
}

// expectCover: the picture is loaded, size pixels wide, and shown.
async function expectCover(img: Locator, size: number): Promise<void> {
  await img.scrollIntoViewIfNeeded();
  await expect(img).toHaveJSProperty("naturalWidth", size);
  await expect(img).toHaveCSS("opacity", "1");
}

async function expectCovers(page: Page): Promise<void> {
  for (const kind of ["artists", "albums"] as const)
    await expectCover(list(page, kind).locator("[data-lead] img"), 500);
  const rows = list(page, "tracks").getByRole("listitem");
  await expect(rows).toHaveCount(3);
  for (const row of await rows.all()) await expectCover(row.locator("img"), 250);
}

async function setCovers(page: Page, on: boolean): Promise<void> {
  await page.goto("/settings/cover-art");
  const card = page.getByRole("region", { name: "Cover art" });
  await card.getByRole("checkbox", { name: "Show covers" }).setChecked(on);
  await card.getByRole("button", { name: "Save cover art" }).click();
  await expect(card.getByRole("status")).toHaveText("Cover art saved.");
}

test.describe.configure({ mode: "serial" });

test.afterAll(async ({ browser }) => {
  await archive("up");
  const page = await browser.newPage();
  await signIn(page);
  await setCovers(page, true);
  await page.close();
});

for (const role of ["guest", "admin"] as const) {
  test(`the ${role} sees covers, from Cassetta only`, async ({ page, baseURL }) => {
    const elsewhere: string[] = [];
    page.on("request", (r) => {
      if (!r.url().startsWith(`${baseURL ?? ""}/`)) elsewhere.push(r.url());
    });
    if (role === "admin") await signIn(page);
    await page.goto(overview);
    await expectCovers(page);
    expect(elsewhere).toEqual([]);
    await expectAccessible(page);
  });
}

test("a cover opened on its own is a picture and nothing else", async ({ page }) => {
  await page.goto(overview);
  const src = await list(page, "albums").locator("[data-lead] img").getAttribute("src");
  const r = await page.goto(src ?? "");
  expect(r?.status()).toBe(200);
  expect(r?.headers()).toMatchObject({
    "content-type": "image/jpeg",
    "x-content-type-options": "nosniff",
    "content-security-policy": "default-src 'none'; sandbox",
    "content-disposition": "inline",
  });
});

test("without the archive the lists show initials, then the covers once it is back", async ({
  browser,
  page,
}) => {
  forgetCovers();
  await archive("down");
  await page.goto(overview);
  const lead = list(page, "artists").locator("[data-lead]");
  await expect(lead).toContainText("EA"); // E2E Artist's initials
  await expect(page.locator("main img")).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect((await page.request.get("/readyz")).status()).toBe(200);

  // The tab shown again asks for the lists again, and so for the covers (the archive said when: in a second).
  await archive("up");
  await expect(async () => {
    await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
    await expect(lead.locator("img")).toHaveCSS("opacity", "1", { timeout: 1_000 });
  }).toPass();
  await expectCovers(page);

  // Stored covers don't need the archive, in a browser that hasn't seen them either.
  await archive("down");
  const context = await browser.newContext();
  const other = await context.newPage();
  await other.goto(overview);
  await expectCovers(other);
  await context.close();
  await archive("up");
});

test("switched off, nobody sees a cover and the archive isn't asked", async ({ browser, page }) => {
  await signIn(page);
  await setCovers(page, false);
  forgetCovers();
  const before = await requests();
  const context = await browser.newContext();
  for (const viewer of [page, await context.newPage()]) {
    await viewer.goto(overview);
    await expect(list(viewer, "albums").locator("[data-lead]")).toContainText("EA");
    await expect(list(viewer, "tracks").getByRole("listitem")).toHaveCount(3);
    await expect(viewer.locator("main img")).toHaveCount(0);
  }
  expect(await requests()).toBe(before);
  await context.close();
  await setCovers(page, true);
  await page.goto(overview);
  await expectCovers(page);
  expect(await requests()).toBe(before + 2); // the album's two sizes, each once
});
