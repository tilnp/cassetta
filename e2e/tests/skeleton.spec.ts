import { expect, test } from "@playwright/test";

import { expectSameGeometry, signIn, skeletonGeometry } from "./helpers";

// ADR-0005: skeletons are the real layout in a loading mode. Each case holds a page's API answers back, records the
// loading layout, and compares it with the loaded one, at desktop and phone widths.
for (const viewport of [
  { width: 1280, height: 900 },
  { width: 390, height: 844 },
]) {
  test.describe(`at ${String(viewport.width)} px`, () => {
    test.use({ viewport });

    test("the settings page's skeleton has the loaded layout", async ({ page }) => {
      await signIn(page);
      const got = await skeletonGeometry(
        page,
        "/settings",
        /\/api\/(settings|syncs)(\?.*)?$/,
        async () => {
          await expect(page.getByRole("region", { name: "ListenBrainz account" })).toContainText(
            "e2e_listener",
          );
        },
      );
      expectSameGeometry(got);
    });
  });
}
