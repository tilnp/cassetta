import { readFile } from "node:fs/promises";

import { expect, test, type APIRequestContext } from "@playwright/test";

import { adminPassword, baseURL, emptyBaseURL, emptyDataDir, lbUser } from "../playwright.config";
import { csrf, expectAccessible, setPassword, signIn } from "./helpers";
import { oneMoreListen } from "./zip";

// Runs last (the backup project): a restore replaces everything the other tests look at (ADR-0019).
const plays = async (request: APIRequestContext) => {
  const r = await request.get("/api/stats/totals?timeframe=all-time");
  return ((await r.json()) as { plays: number }).plays;
};

test("a backup puts back what was there when it was made", async ({ page }) => {
  await signIn(page);
  const before = await plays(page.request);
  expect(before).toBeGreaterThan(0);

  await page.goto("/settings/data");
  const data = page.getByRole("region", { name: "Data" });
  const downloading = page.waitForEvent("download");
  await data.getByRole("button", { name: "Download a backup" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toMatch(/^cassetta-backup-[\d-]+\.zip$/);
  await expect(data.getByText("The download has started.")).toBeVisible();
  const backup = await readFile(await download.path());

  // One more listen, and another setting.
  await data.getByLabel("ListenBrainz export (.zip)").setInputFiles({
    name: "more.zip",
    mimeType: "application/zip",
    buffer: oneMoreListen(lbUser),
  });
  await data.getByRole("button", { name: "Import" }).click();
  await expect(data.getByRole("region", { name: "Import finished" })).toBeVisible({
    timeout: 15_000,
  });
  expect(await plays(page.request)).toBe(before + 1);
  const off = await page.request.put("/api/settings/cover-art", {
    headers: csrf,
    data: { enabled: false },
  });
  expect(off.status()).toBe(200);

  await data.getByRole("button", { name: "Restore a backup…" }).click();
  const dialog = page.getByRole("dialog", { name: "Restore a backup" });
  await expectAccessible(page);
  const replace = dialog.getByRole("button", { name: "Replace everything" });
  await dialog.getByLabel("Backup (.zip)").setInputFiles({
    name: "backup.zip",
    mimeType: "application/zip",
    buffer: backup,
  });
  await expect(replace).toBeDisabled();
  await dialog.getByLabel("Type “replace” to confirm").fill("replace");
  await replace.click();

  await expect(dialog).toBeHidden();
  const outcome = data.getByText(/listens restored from the backup of/);
  await expect(outcome).toBeVisible({ timeout: 15_000 });
  await expect(outcome).toContainText(`${String(before)} listens`);
  await expect(data.getByRole("region", { name: "Import finished" })).toBeHidden();
  await expectAccessible(page);
  expect(await plays(page.request)).toBe(before);
  const settings = (await (await page.request.get("/api/settings")).json()) as {
    coverArt: { enabled: boolean };
  };
  expect(settings.coverArt.enabled).toBe(true); // and the admin is still signed in

  await data.getByRole("link", { name: "See the overview" }).click();
  await page.goto("/?timeframe=all-time");
  await expect(page.getByRole("region", { name: "All time" })).toContainText(
    `Plays${String(before)}`,
  );
});

test("the dialog closes on Esc, and focus returns", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings/data");
  const open = page.getByRole("button", { name: "Restore a backup…" });
  await open.click();
  const dialog = page.getByRole("dialog", { name: "Restore a backup" });
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(open).toBeFocused();
});

test("the setup page of an empty server restores the backup of another one", async ({
  page,
  playwright,
}) => {
  const other = await playwright.request.newContext({ baseURL });
  const session = await other.post("/api/session", {
    headers: csrf,
    data: { password: adminPassword },
  });
  expect(session.status()).toBe(200);
  const backup = await (await other.get("/api/backup")).body();
  const listens = await plays(other);
  await other.dispose();

  setPassword(emptyDataDir);
  await page.goto(`${emptyBaseURL}/login`);
  await page.getByLabel("Password").fill(adminPassword);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Set up Cassetta" })).toBeVisible();
  const restore = page.getByRole("region", { name: "Restore a backup" });
  await restore.getByLabel("Backup (.zip)").setInputFiles({
    name: "backup.zip",
    mimeType: "application/zip",
    buffer: backup,
  });
  await restore.getByRole("button", { name: "Restore" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible({
    timeout: 15_000,
  });
  await page.goto(`${emptyBaseURL}/?timeframe=all-time`);
  await expect(page.getByRole("region", { name: "All time" })).toContainText(
    `Plays${String(listens)}`,
  );
});
