import { expect, test } from "@playwright/test";

import { lbUser } from "../playwright.config";
import { signIn } from "./helpers";
import { lbExport } from "./zip";

// Runs after first-run (the import project): the admin uploads an export of the account in Settings › Data and the
// overview shows its listens.
test("setup → import → the overview shows the listens", async ({ page }) => {
  await signIn(page);
  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Settings" })
    .click();
  await page
    .getByRole("navigation", { name: "Settings sections" })
    .getByRole("link", { name: "Data" })
    .click();
  const data = page.getByRole("region", { name: "Data" });
  await data.getByLabel("ListenBrainz export (.zip)").setInputFiles({
    name: `listenbrainz_${lbUser}.zip`,
    mimeType: "application/zip",
    buffer: lbExport(lbUser),
  });
  await data.getByRole("button", { name: "Import" }).click();

  const report = data.getByRole("region", { name: "Import finished" });
  await expect(report).toBeVisible({ timeout: 15_000 });
  await expect(report).toContainText("New listens3");
  await expect(page).toHaveURL(/\/settings\/data\?job=\d+$/);
  await expect(
    page.getByRole("navigation", { name: "Settings sections" }).getByRole("link", { name: "Data" }),
  ).toHaveAttribute("aria-current", "page");

  await report.getByRole("link", { name: "See the overview" }).click();
  const totals = page.getByRole("region", { name: "All time" });
  await expect(totals).toContainText("Plays3");
  await expect(totals).toContainText("Artists1");
});
