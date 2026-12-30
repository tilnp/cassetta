import { readFileSync } from "node:fs";

import { expect, test } from "@playwright/test";

import { releaseNotes } from "../../web/src/features/about/changelog.ts";
import { adminPassword, lbUser } from "../playwright.config";
import { csrf, expectAccessible } from "../tests/helpers";
import { lbExport } from "../tests/zip";

// The image's smoke (make docker-test): on a container's empty /data, the admin sets a password with the code from the
// container's log (CASSETTA_SETUP_CODE), names the account and imports an export, and the overview shows it, to the admin
// and to a guest. Secure cookies stay on, as in production (Chromium treats 127.0.0.1 as a secure origin).
test("setup → import → the overview, in the container", async ({ page, browser }) => {
  expect(await (await page.request.get("/api/setup")).json()).toMatchObject({
    complete: false,
    passwordNeeded: true,
    secureCookies: true,
  });

  await page.goto("/");
  await page.getByLabel("Setup code").fill(process.env["CASSETTA_SETUP_CODE"] ?? "");
  await page.getByLabel("New password").fill(adminPassword);
  await page.getByLabel("Repeat the password").fill(adminPassword);
  await page.getByRole("button", { name: "Set the password" }).click();
  await expect(page.getByLabel("ListenBrainz username")).toBeVisible();

  // No scheduled sync: the container would ask the real ListenBrainz.
  const schedule = await page.request.put("/api/settings/sync-schedule", {
    headers: csrf,
    data: { enabled: false, intervalHours: 6 },
  });
  expect(schedule.status()).toBe(200);
  await page.getByLabel("ListenBrainz username").fill(lbUser);
  await page.getByRole("button", { name: "Save and continue" }).click();
  await expect(page.getByRole("heading", { name: "No listens yet" })).toBeVisible();

  await page.getByRole("link", { name: "Import an export" }).click();
  const data = page.getByRole("region", { name: "Data" });
  await data.getByLabel("ListenBrainz export (.zip)").setInputFiles({
    name: `listenbrainz_${lbUser}.zip`,
    mimeType: "application/zip",
    buffer: lbExport(lbUser),
  });
  await data.getByRole("button", { name: "Import" }).click();
  const report = data.getByRole("region", { name: "Import finished" });
  await expect(report).toContainText("New listens3", { timeout: 15_000 });

  await report.getByRole("link", { name: "See the overview" }).click();
  await expect(page.getByRole("region", { name: "All time" })).toContainText("Plays3");
  await page.goto("/?timeframe=all-time");
  await expect(page.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
  // As many weeks as fit the card (docs/design.md, Heatmap).
  await expect(
    page.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ }),
  ).toBeVisible();
  await expectAccessible(page);

  // A guest (a fresh context: no session) sees the all-time stats and the heatmap (on by default for a new
  // installation, ADR-0014 amendment 2026-12-14).
  const guest = await browser.newPage();
  await guest.goto("/?timeframe=all-time");
  await expect(guest.getByRole("region", { name: "All time" })).toContainText("Plays3");
  await expect(guest.getByRole("region", { name: "Top artists" })).toContainText("E2E Artist");
  await expect(
    guest.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ }),
  ).toBeVisible();
  await guest.close();
});

// The image's build hands its version and the changelog to the web app (Dockerfile). Right after a release an rc has nothing to say.
test("About has the image's version and what is new in it", async ({ page }) => {
  const { version } = (await (await page.request.get("/readyz")).json()) as { version: string };
  await page.goto("/about");
  await expect(page.getByRole("region", { name: "Info" })).toContainText(`Version${version}`);
  const notes = releaseNotes(readFileSync("../CHANGELOG.md", "utf8"), version);
  const section = page.getByRole("region", { name: `New in ${version}` });
  await expect(section).toHaveCount(notes ? 1 : 0);
  if (notes) await expect(section.getByRole("listitem").first()).toBeVisible();
  await expectAccessible(page);
});
