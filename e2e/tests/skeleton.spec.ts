import { expect } from "@playwright/test";

import { LAYOUT, test } from "./fixtures";
import { expectSameGeometry, signIn, skeletonGeometry } from "./helpers";

// ADR-0005: skeletons are the real layout in a loading mode. Each case holds a page's API answers back, records the
// loading layout, and compares it with the loaded one, at desktop and phone widths.
for (const viewport of [
  { width: 1280, height: 900 },
  { width: 390, height: 844 },
]) {
  test.describe(`at ${String(viewport.width)} px`, () => {
    test.use({ viewport });

    // The settings' pages that load the settings (docs/design.md, Settings), each with what shows once loaded.
    for (const [section, loaded] of [
      ["account", "e2e_listener"],
      ["timezone", "Timezone"],
      ["guest-access", "Overview periods"],
      ["rewind", "Most played"],
      ["sync", "Latest syncs"],
      ["schedule", "Sync on a schedule"],
      ["cover-art", "Show covers"],
    ] as const) {
      // On a phone, what guests get of a card of Rewind takes one line or more, which isn't known before it is there.
      if (section === "rewind" && viewport.width < 768) continue;
      test(
        `the settings' ${section} page's skeleton has the loaded layout`,
        LAYOUT,
        async ({ page }) => {
          await signIn(page);
          const got = await skeletonGeometry(
            page,
            `/settings/${section}`,
            /\/api\/(settings|syncs)(\?.*)?$/,
            async () => {
              await expect(page.getByRole("main")).toContainText(loaded);
            },
          );
          expectSameGeometry(got);
        },
      );
    }
  });
}
