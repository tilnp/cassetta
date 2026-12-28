import { expect, test, type Page } from "@playwright/test";

import { adminPassword } from "../playwright.config";

test("a guest signs in from an admin page, comes back to it and signs out", async ({ page }) => {
  await page.goto("/import");
  await expect(page).toHaveURL(/\/login\?next=%2Fimport$/);

  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong password.");

  await page.getByLabel("Password").fill(adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  // /import is an alias of Settings › Data (owner, PR #11), its own page (2026-12-15).
  await expect(page).toHaveURL(/\/settings\/data$/);
  await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Data" }).getByLabel("ListenBrainz export (.zip)"),
  ).toBeVisible();

  // Signing out lives in Settings → Account (docs/design.md), never in the navigation.
  const nav = page.getByRole("navigation", { name: "Main" });
  await expect(nav.getByRole("button")).toHaveCount(0);
  await nav.getByRole("link", { name: "Settings" }).click();
  await page
    .getByRole("navigation", { name: "Settings sections" })
    .getByRole("link", { name: "Account" })
    .click();
  await page
    .getByRole("region", { name: "Account" })
    .getByRole("button", { name: "Sign out" })
    .click();
  // Settings › Sign in, to come back to Account (docs/design.md, Settings).
  await expect(page).toHaveURL(/\/settings\/sign-in\?next=%2Fsettings%2Faccount$/);
  await expect(page.getByRole("region", { name: "Sign in" }).getByLabel("Password")).toBeVisible();
  await expect(page.getByRole("region", { name: "Account" })).toHaveCount(0);
  await page.goto("/import");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
});

// By hand on the page, not through the API as the other tests do: it is the page that tells the other tabs.
async function signInOnPage(page: Page) {
  await page.goto("/settings/sign-in");
  await page.getByLabel("Password").fill(adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("region", { name: "Sign in" })).toHaveCount(0);
}

async function signOutOnPage(page: Page) {
  await page.goto("/settings/account");
  await page
    .getByRole("region", { name: "Account" })
    .getByRole("button", { name: "Sign out" })
    .click();
  await expect(page.getByRole("region", { name: "Sign in" })).toBeVisible();
}

// ADR-0012: no page of a guest may keep what it got while another tab of the browser was signed in. The tabs tell each
// other at once, so nothing here waits for a check (every minute, or when a tab becomes visible).
test("a sign-in and a sign-out reach the browser's other tab at once", async ({
  page,
  context,
}) => {
  const other = await context.newPage();
  await page.goto("/settings");
  await other.goto("/settings");
  const sections = page.getByRole("navigation", { name: "Settings sections" });
  await expect(sections.getByRole("link", { name: "Sign in" })).toBeVisible();

  await signInOnPage(other);
  await expect(sections.getByRole("link", { name: "Account" })).toBeVisible();

  await signOutOnPage(other);
  await expect(sections.getByRole("link", { name: "Sign in" })).toBeVisible();
  await expect(sections.getByRole("link", { name: "Account" })).toHaveCount(0);
});

test("a guest's tab asks for its statistics again when the other tab signs out", async ({
  page,
  context,
}) => {
  const other = await context.newPage();
  await page.goto("/?timeframe=all-time");
  await expect(
    page.getByRole("region", { name: "Top artists" }).getByRole("listitem"),
  ).not.toHaveCount(0);
  // From here on its session is never answered, so the tab counts as a guest's all along.
  await page.route("**/api/session", () => undefined);
  const asked = page.waitForRequest("**/api/session");
  await signInOnPage(other);
  await asked;

  const again = page.waitForRequest("**/api/stats/top-artists?*");
  await signOutOnPage(other);
  await again;
  await expect(
    page.getByRole("region", { name: "Top artists" }).getByRole("listitem"),
  ).not.toHaveCount(0);
});
