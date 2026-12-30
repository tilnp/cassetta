import { expect, test } from "@playwright/test";

import { background, DARK, firstPaint, LIGHT, MOSS, store } from "./themes";

// A guest's theme, in their browser (ADR-0035). The admin's is in admin-theme.spec.ts, the rules of the colors in web/src/theme/ and
// web/src/styles/tokens.test.ts.

for (const [scheme, want] of [
  ["light", LIGHT],
  ["dark", DARK],
] as const)
  test(`without a choice the first paint has the system's scheme: ${scheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    expect(await firstPaint(page, "/")).toBe(want);
  });

test("a guest's theme is there at the first paint, in a second tab too", async ({
  page,
  context,
}) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/settings/appearance");
  await store(page, "cassetta.theme", "moss");
  expect(await firstPaint(page, "/")).toBe(MOSS);
  expect(await background(page)).toBe(MOSS); // and the app leaves it

  const second = await context.newPage();
  await second.emulateMedia({ colorScheme: "light" });
  expect(await firstPaint(second, "/settings/appearance")).toBe(MOSS);
});

// Every open tab follows, the one that was chosen in and the others.
test("a theme chosen in one tab is the other's at once", async ({ page, context }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/settings/appearance");
  const second = await context.newPage();
  await second.emulateMedia({ colorScheme: "light" });
  await second.goto("/settings/appearance");
  await expect(second.getByRole("radio", { name: "Automatic" })).toBeChecked();

  await page.getByRole("radio", { name: "Moss" }).check();
  await expect.poll(() => background(page)).toBe(MOSS);
  await expect.poll(() => background(second)).toBe(MOSS);
  await expect(second.getByRole("radio", { name: "Moss" })).toBeChecked();
});
