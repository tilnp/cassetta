import { expect, test } from "@playwright/test";

import { signIn } from "./helpers";

const totals = /\/api\/stats\/totals\?/;

// A 5xx shows the admin its request id (to find the server's log line) and a guest the generic message alone
// (ADR-0012 amendment 2026-12-13); Try again recovers for both.
for (const admin of [true, false]) {
  test(`a server error ${admin ? "shows the admin" : "hides from a guest"} the request id, and Try again recovers`, async ({
    page,
  }) => {
    if (admin) await signIn(page);
    let fail = true;
    await page.route(totals, async (route) => {
      if (!fail) return route.continue();
      return route.fulfill({
        status: 500,
        contentType: "application/problem+json",
        body: JSON.stringify({
          type: "about:blank",
          title: "Internal Server Error",
          status: 500,
          requestId: "e2e-req-1",
        }),
      });
    });
    await page.goto("/");
    const alert = page.getByRole("alert");
    await expect(alert).toContainText("Something went wrong", { timeout: 15_000 }); // after two retries
    if (admin) await expect(alert).toContainText("e2e-req-1");
    else await expect(alert).not.toContainText("e2e-req-1");
    fail = false;
    await alert.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("region", { name: "All time" })).toContainText("Plays3");
  });
}

test("an unreachable server shows offline", async ({ page }) => {
  await page.route(totals, (route) => route.abort("internetdisconnected"));
  await page.goto("/");
  await expect(page.getByRole("alert")).toContainText("Can't reach Cassetta", { timeout: 15_000 });
  await expect(page.getByRole("alert").getByRole("button", { name: "Try again" })).toBeVisible();
});

test("no listens shows the empty state", async ({ page }) => {
  await page.route(totals, (route) =>
    route.fulfill({
      json: {
        timeframe: { kind: "all-time", first: null, last: null },
        plays: 0,
        durationMs: 0,
        artists: 0,
        releases: 0,
        tracks: 0,
      },
    }),
  );
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "No listens yet" })).toBeVisible();
  await expect(page.getByText("There is nothing to show yet.")).toBeVisible(); // a guest: no admin links
});

test("an unknown address shows the not-found page", async ({ page }) => {
  await page.goto("/no/such/page");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveTitle("Page not found · Cassetta");
  await page.getByRole("link", { name: "Go to the overview" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
});
