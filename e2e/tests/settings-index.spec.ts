import { expect, test } from "@playwright/test";

import { signIn } from "./helpers";

// docs/design.md: the admin's settings have a sticky index at the left; a link scrolls to its section and the index
// marks the section in view.
test.use({ viewport: { width: 1280, height: 700 } });

test("the settings index stays in view and follows the sections", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings");
  const index = page.getByRole("navigation", { name: "Settings sections" });
  await expect(page.getByRole("region", { name: "ListenBrainz account" })).toContainText(
    "e2e_listener",
  );
  await expect(index.getByRole("link", { name: "Appearance" })).toHaveAttribute(
    "aria-current",
    "location",
  );

  await index.getByRole("link", { name: "Account", exact: true }).click();
  await expect(page).toHaveURL(/#account$/);
  await expect(index.getByRole("link", { name: "Account", exact: true })).toHaveAttribute(
    "aria-current",
    "location",
  );
  await expect(index.getByRole("link", { name: "Appearance" })).not.toHaveAttribute("aria-current");
  const box = await index.boundingBox();
  expect(box?.y ?? -1).toBeGreaterThanOrEqual(0);
  expect(box?.y ?? 1000).toBeLessThan(100);
});
