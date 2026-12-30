import { expect, test, type Page } from "@playwright/test";

import { csrf, signIn } from "./helpers";
import { background, firstPaint, LIGHT, MOSS, SAND, store } from "./themes";

// The admin's theme (ADR-0035): on every page and device of theirs, and on no guest's. In a project of its own, since the other tests share the server and
// look at pages in the default colors.
test.describe.configure({ mode: "serial" });

async function choose(page: Page, theme: string) {
  const r = await page.request.put("/api/settings/theme", { headers: csrf, data: { theme } });
  expect(r.status()).toBe(200);
}

test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
});

test.afterAll(async ({ browser }) => {
  const page = await browser.newPage();
  await signIn(page);
  await choose(page, "automatic");
  await page.close();
});

test("the admin's theme follows them: another tab, another device, the first paint; not to a guest", async ({
  page,
  context,
  browser,
}) => {
  await signIn(page);
  await page.goto("/settings/appearance");
  const second = await context.newPage();
  await second.goto("/settings/appearance");
  await expect(second.getByRole("radio", { name: "Default light" })).toBeEnabled();

  await page.getByRole("radio", { name: "Moss" }).check();
  await expect.poll(() => background(page)).toBe(MOSS);
  await expect.poll(() => background(second)).toBe(MOSS);
  expect(await firstPaint(second, "/")).toBe(MOSS);
  expect(await background(second)).toBe(MOSS); // and the app leaves it

  const away = await browser.newContext({ colorScheme: "light" });
  const device = await away.newPage();
  await device.goto("/");
  await expect(device.getByRole("banner")).toBeVisible();
  expect(await background(device)).toBe(LIGHT); // a guest so far
  await signIn(device);
  await device.goto("/");
  await expect.poll(() => background(device)).toBe(MOSS);
  await away.close();
});

// A theme only sets colors (ADR-0035): nothing is asked for again, in the tab it is chosen in and in one that shows statistics.
test("a theme change loads no statistic", async ({ page, context }) => {
  await signIn(page);
  await choose(page, "automatic");
  const overview = await context.newPage();
  const rewind = await context.newPage();
  await overview.goto("/?timeframe=all-time");
  await rewind.goto("/rewind/2023");
  await page.goto("/settings/appearance");
  for (const [tab, region] of [
    [overview, "Top tracks"],
    [rewind, "Top artists"],
  ] as const) {
    await expect(tab.getByRole("region", { name: region, exact: true })).toBeVisible();
    await tab.waitForLoadState("networkidle");
  }
  const asked: string[] = [];
  for (const tab of [page, overview, rewind])
    tab.on("request", (r) => asked.push(`${r.method()} ${new URL(r.url()).pathname}`));
  await page.getByRole("radio", { name: "Moss" }).check();
  for (const tab of [page, overview, rewind]) await expect.poll(() => background(tab)).toBe(MOSS);
  await overview.waitForLoadState("networkidle");
  expect(asked.filter((r) => /stats|rewind|viewer|art/.test(r))).toEqual([]);
  expect(asked).toContain("PUT /api/settings/theme");
});

// The admin's own theme: made in the editor, on their other device, and nowhere in anything a guest is sent.
test("the admin's own theme is on their other device, and in no answer to a guest", async ({
  page,
  browser,
}) => {
  await signIn(page);
  await choose(page, "automatic"); // the new theme starts from its colors
  await page.goto("/settings/appearance");
  await expect(page.getByRole("radio", { name: "Automatic (system)" })).toBeEnabled();
  await page.getByRole("button", { name: "New theme" }).click();
  await page.getByLabel("Name").fill("Zebra crossing");
  await page.getByLabel("Hex code").fill("#f1e2d3");
  await page.getByRole("button", { name: "Save theme" }).click();
  await expect(page.getByRole("radio", { name: "Zebra crossing" })).toBeChecked();
  const themes = (await (await page.request.get("/api/settings/themes")).json()) as {
    own: { id: string }[];
  };
  const id = themes.own[0]!.id;

  const away = await browser.newContext({ colorScheme: "light" });
  const guest = await away.newPage();
  const answers: Promise<string>[] = [];
  guest.on("response", (r) => {
    const headers = JSON.stringify(r.headers());
    answers.push(
      r.text().then(
        (body) => `${r.url()} ${headers} ${body}`,
        () => `${r.url()} ${headers}`, // a redirect has no body
      ),
    );
  });
  for (const path of ["/", "/rewind", "/rewind/2023", "/settings/appearance", "/settings/info"]) {
    await guest.goto(path);
    await guest.waitForLoadState("networkidle");
  }
  expect(await background(guest)).toBe(LIGHT);
  for (const path of [
    "/api/viewer",
    "/api/session",
    "/api/setup",
    "/api/settings",
    "/api/settings/themes",
    `/api/settings/themes/${id}`,
  ]) {
    const r = await guest.request.get(path);
    answers.push(r.text());
    if (path.startsWith("/api/settings")) expect(r.status(), path).not.toBe(200);
  }
  const sent = await Promise.all(answers);
  expect(sent.length).toBeGreaterThan(15);
  for (const trace of ["Zebra", "#f1e2d3", id])
    expect(sent.filter((a) => a.includes(trace)).map((a) => a.slice(0, 120))).toEqual([]);

  await signIn(guest);
  await guest.goto("/settings/appearance");
  await expect(guest.getByRole("radio", { name: "Zebra crossing" })).toBeChecked();
  await expect.poll(() => background(guest)).toBe("rgb(241, 226, 211)");
  await away.close();

  await page.getByRole("button", { name: "Delete Zebra crossing" }).click();
  await page.getByRole("button", { name: "Delete theme" }).click();
  await expect(page.getByRole("radio", { name: "Automatic (system)" })).toBeChecked();
  await expect.poll(() => background(page)).toBe(LIGHT);
});

// The browser forgets the admin's look at the sign-out, so not even the next page's first paint has it.
test("after a sign-out the browser has its own choice again", async ({ page }) => {
  await signIn(page);
  await choose(page, "moss");
  await page.goto("/settings/account");
  await store(page, "cassetta.theme", "sand");
  await expect.poll(() => background(page)).toBe(MOSS);
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect.poll(() => background(page)).toBe(SAND);
  expect(await page.evaluate(() => localStorage.getItem("cassetta.admin-theme"))).toBeNull();
  expect(await firstPaint(page, "/")).toBe(SAND);
});

// The shade behind a modal was a fixed color before there were themes: now half the theme's text color, or black in a dark theme.
for (const [theme, want] of [
  ["default-light", [27, 25, 22, 0.5]],
  ["default-dark", [0, 0, 0, 0.6]],
  ["sand", [35, 32, 16, 0.5]],
  ["moss", [0, 0, 0, 0.6]],
] as const)
  test(`the shade behind a modal: ${theme}`, async ({ page }) => {
    await signIn(page); // a guest has no Show more
    await choose(page, theme);
    await page.goto("/settings/info");
    await expect
      .poll(() => page.evaluate(() => localStorage.getItem("cassetta.admin-theme")))
      .toBe(JSON.stringify(theme));
    await page.goto("/?top=artists");
    await expect(page.getByRole("dialog")).toBeVisible();
    const color = await page.evaluate(
      () => getComputedStyle(document.querySelector("dialog")!, "::backdrop").backgroundColor,
    );
    const parts = (color.match(/[\d.]+/g) ?? []).map(Number);
    const rgb = parts
      .slice(0, 3)
      .map((v) => (color.startsWith("color(") ? Math.round(v * 255) : v));
    expect([...rgb, parts[3]]).toEqual(want);
  });
