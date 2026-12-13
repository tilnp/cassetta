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
  await expect(
    page.getByRole("heading", { level: 1, name: "Import a ListenBrainz export" }),
  ).toBeVisible();

  // Signing out lives in Settings → Account (docs/design.md), never in the navigation.
  const nav = page.getByRole("navigation", { name: "Main" });
  await expect(nav.getByRole("button")).toHaveCount(0);
  await nav.getByRole("link", { name: "Settings" }).click();
  await page
    .getByRole("region", { name: "Account" })
    .getByRole("button", { name: "Sign out" })
    .click();
  await expect(page.getByRole("main").getByRole("link", { name: "Sign in" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Account" })).toHaveCount(0);
  await page.goto("/import");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
});
