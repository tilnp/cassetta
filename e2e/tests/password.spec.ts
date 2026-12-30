import { expect, test, type Page } from "@playwright/test";

import { adminPassword, dataDir } from "../playwright.config";
import { expectAccessible, setPassword } from "./helpers";

// A project of its own (playwright.config.ts): a change ends every session on the server that the tests share.
const newPassword = "e2e another password, test only";

test.afterEach(() => {
  setPassword(dataDir); // the one the others sign in with, also when a test fails halfway
});

const signInForm = (page: Page) => page.getByRole("region", { name: "Sign in" });

async function submitPassword(page: Page, password: string) {
  await signInForm(page).getByLabel("Password").fill(password);
  await signInForm(page).getByRole("button", { name: "Sign in" }).click();
}

const onAccount = (page: Page) =>
  expect(page.getByRole("region", { name: "Change the password" })).toBeVisible();

test("the admin changes the password: other devices are signed out, this browser's tabs go on", async ({
  page,
  context,
  browser,
}) => {
  await page.goto("/settings/account");
  await submitPassword(page, adminPassword);
  await onAccount(page);
  const tab = await context.newPage();
  await tab.goto("/settings/timezone");
  await expect(tab.getByRole("region", { name: "Timezone" })).toBeVisible();
  const elsewhere = await browser.newContext();
  const device = await elsewhere.newPage();
  await device.goto("/settings/account");
  await submitPassword(device, adminPassword);
  await onAccount(device);
  const [oldCookie] = await context.cookies();

  const card = page.getByRole("region", { name: "Change the password" });
  const current = card.getByLabel("Current password");
  await current.fill("not the password");
  await card.getByLabel("New password").fill(newPassword);
  await card.getByLabel("Repeat the password").fill(newPassword);
  await page.keyboard.press("Enter");
  await expect(current).toHaveAccessibleDescription("Wrong password.");
  await expect(current).toBeFocused();
  await expect(page).toHaveURL(/\/settings\/account$/);
  await expectAccessible(page);

  await current.fill(adminPassword);
  await card.getByRole("button", { name: "Change the password" }).click();
  await expect(card.getByText("Password changed. All other devices are signed out.")).toBeVisible();
  for (const name of ["Current password", "New password", "Repeat the password"])
    await expect(card.getByLabel(name)).toHaveValue("");
  await expectAccessible(page);
  const [newCookie] = await context.cookies();
  expect(newCookie?.name).toBe(oldCookie?.name);
  expect(newCookie?.value).not.toBe(oldCookie?.value);

  // The other tab has the new cookie too.
  await tab
    .getByRole("navigation", { name: "Settings sections" })
    .getByRole("link", { name: "Account", exact: true })
    .click();
  await onAccount(tab);
  await tab.reload();
  await onAccount(tab);

  await device.reload();
  await expect(signInForm(device)).toBeVisible();
  await submitPassword(device, adminPassword);
  await expect(device.getByRole("alert")).toHaveText("Wrong password.");
  await submitPassword(device, newPassword);
  await onAccount(device);
  await page.reload(); // that sign-in ended nobody else's session
  await onAccount(page);
  await elsewhere.close();
});
