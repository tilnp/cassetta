import { expect, test } from "@playwright/test";

import { lbUser } from "../playwright.config";
import { signIn } from "./helpers";
import { lbExport } from "./zip";

// Runs after first-run (the import project): the admin uploads an export of the account and the overview shows its
// listens.
test("setup → import → the overview shows the listens", async ({ page }) => {
  await signIn(page);
  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await page
    .getByRole("region", { name: "Data" })
    .getByRole("link", { name: "Import a ListenBrainz export" })
    .click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Import a ListenBrainz export" }),
  ).toBeVisible();

  await page.getByLabel("ListenBrainz export (.zip)").setInputFiles({
    name: `listenbrainz_${lbUser}.zip`,
    mimeType: "application/zip",
    buffer: lbExport(lbUser),
  });
  await page.getByRole("button", { name: "Import" }).click();

  const report = page.getByRole("region", { name: "Import finished" });
  await expect(report).toBeVisible({ timeout: 15_000 });
  await expect(report).toContainText("New listens3");
  await expect(page).toHaveURL(/\/import\?job=\d+$/);

  await report.getByRole("link", { name: "See the overview" }).click();
  const totals = page.getByRole("region", { name: "All time" });
  await expect(totals).toContainText("Plays3");
  await expect(totals).toContainText("Artists1");
});
