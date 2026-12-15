import { expect, test } from "@playwright/test";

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
