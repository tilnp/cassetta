import { expect } from "@playwright/test";

import { LAYOUT, test } from "./fixtures";
import { expectAccessible } from "./helpers";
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
  await expect(second.getByRole("radio", { name: "Automatic (system)" })).toBeChecked();

  await page.getByRole("radio", { name: "Moss" }).check();
  await expect.poll(() => background(page)).toBe(MOSS);
  await expect.poll(() => background(second)).toBe(MOSS);
  await expect(second.getByRole("radio", { name: "Moss" })).toBeChecked();
});

// A guest's own theme from the editor to the page (its rules are in web/src/features/settings/ThemeEditor.test.tsx).
test("a guest makes a theme, has it after a reload, and deletes it", async ({ page }) => {
  await page.goto("/settings/appearance");
  const before = await background(page);
  await page.getByRole("button", { name: "New theme" }).click();
  const editor = page.getByRole("dialog", { name: "New theme" });
  await editor.getByLabel("Name").fill("Harbor");
  await editor.getByRole("radio", { name: "Background" }).check();
  await editor.getByLabel("Hex code").fill("#f0f4ff");
  expect(await background(page)).toBe(before);
  await expectAccessible(page);
  await editor.getByRole("button", { name: "Save theme" }).click();
  await expect(editor).toHaveCount(0);
  await expect.poll(() => background(page)).toBe("rgb(240, 244, 255)");
  await expect(page.getByRole("button", { name: "New theme" })).toBeFocused();
  expect(await firstPaint(page, "/settings/appearance")).toBe("rgb(240, 244, 255)");
  await expect(page.getByRole("radio", { name: "Harbor" })).toBeChecked();

  await page.getByRole("button", { name: "Delete Harbor" }).click();
  await page.getByRole("button", { name: "Delete theme" }).click();
  await expect(page.getByRole("radio", { name: "Harbor" })).toHaveCount(0);
  await expect.poll(() => background(page)).toBe(before);
});

// The file goes through the browser's own download and file field, which the Content-Security-Policy must let through.
test("a theme goes out as a file and comes back in", async ({ page }) => {
  const refused: string[] = [];
  page.on("console", (m) => {
    if (m.type() === "error") refused.push(m.text());
  });
  await page.goto("/settings/appearance");
  await page.getByRole("radio", { name: "Moss" }).check();
  await page.getByRole("button", { name: "New theme" }).click();
  await page.getByLabel("Name").fill("Fern & Co");
  await page.getByRole("button", { name: "Save theme" }).click();
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export Fern & Co" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toBe("cassetta-theme-Fern-Co.json");
  const file = await download.path();
  await page.getByRole("button", { name: "Delete Fern & Co" }).click();
  await page.getByRole("button", { name: "Delete theme" }).click();
  await expect(page.getByRole("radio", { name: "Fern & Co" })).toHaveCount(0);

  const choosing = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Import theme" }).click();
  await (await choosing).setFiles(file);
  const editor = page.getByRole("dialog", { name: "Import theme" });
  await expect(editor.getByLabel("Name")).toHaveValue("Fern & Co");
  await editor.getByRole("button", { name: "Save theme" }).click();
  await expect(page.getByRole("radio", { name: "Fern & Co" })).toBeChecked();
  await expect.poll(() => background(page)).toBe(MOSS);
  expect(refused).toEqual([]);
});

// The owner's: twelve in pairs, so none is left alone, one's own below, and the arrow keys go the way one reads.
for (const [width, rows] of [
  [
    1280,
    [
      ["Automatic (system)", "Default light"],
      ["Default dark", "Midnight"],
      ["Violet", "Moss"],
      ["Rose", "Graphite"],
      ["Sand", "Mint"],
      ["High contrast light", "High contrast dark"],
      ["Sunset"],
    ],
  ],
  [
    390,
    [
      ["Automatic (system)"],
      ["Default light"],
      ["Default dark"],
      ["Midnight"],
      ["Violet"],
      ["Moss"],
      ["Rose"],
      ["Graphite"],
      ["Sand"],
      ["Mint"],
      ["High contrast light"],
      ["High contrast dark"],
      ["Sunset"],
    ],
  ],
] as const)
  test(
    `the themes' places and the arrow keys' way at ${String(width)} px`,
    LAYOUT,
    async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto("/settings/appearance");
      const colors = {
        background: "#101010",
        surface: "#202020",
        border: "#303030",
        text: "#f0f0f0",
        mutedText: "#b0b0b0",
        accent: "#ff9050",
      };
      await store(
        page,
        "cassetta.themes",
        JSON.stringify([{ id: "00112233aabbccdd", name: "Sunset", colors }]),
      );
      await page.reload();
      const radios = page.locator('#appearance input[type="radio"]'); // not by role: docs/testing.md, Firefox
      await expect(radios).toHaveCount(13);
      const tiles = await radios.evaluateAll((all) =>
        all.map((r) => {
          const { left, top, height } = (r.closest("label") ?? r).getBoundingClientRect();
          return { name: r.closest("label")?.textContent ?? "", left, top, height };
        }),
      );
      const seen = [...new Set(tiles.map((t) => t.top))]
        .sort((a, b) => a - b)
        .map((top) => tiles.filter((t) => t.top === top).sort((a, b) => a.left - b.left))
        .map((row) => row.map((t) => t.name));
      expect(seen).toEqual(rows);
      expect(new Set(tiles.map((t) => t.height)).size, "one size").toBe(1);
      await page.getByRole("radio", { name: "Automatic (system)" }).focus();
      for (const name of rows.flat().slice(1)) {
        await page.keyboard.press("ArrowDown");
        await expect(page.getByRole("radio", { name })).toBeFocused();
        await expect(page.getByRole("radio", { name })).toBeChecked();
      }
    },
  );

// The default colors are in a11y.spec.ts, on every page.
for (const theme of [
  "midnight",
  "violet",
  "moss",
  "rose",
  "graphite",
  "sand",
  "mint",
  "high-contrast-light",
  "high-contrast-dark",
])
  test(`axe in every theme: ${theme}`, async ({ page }) => {
    await page.goto("/settings/appearance");
    await store(page, "cassetta.theme", theme);
    for (const [path, region] of [
      ["/?timeframe=all-time", "Top tracks"],
      ["/rewind/2023", "Top artists"],
      ["/settings/appearance", "Appearance"],
    ] as const) {
      await page.goto(path);
      await expect(page.getByRole("region", { name: region, exact: true })).toBeVisible();
      await expect(page.getByRole("status").filter({ hasText: /^Loading / })).toHaveCount(0);
      await expectAccessible(page, ["light"]); // the system's scheme changes nothing in a chosen theme
    }
  });

// The owner's: on a phone the sample stays in view while a color is changed, whatever is used to change it.
for (const viewport of [
  { width: 390, height: 844 },
  { width: 360, height: 640 },
])
  test(`the sample stays in view on a phone: ${String(viewport.width)} × ${String(viewport.height)}`, async ({
    page,
  }) => {
    await page.setViewportSize(viewport);
    await page.goto("/settings/appearance");
    await page.getByRole("button", { name: "New theme" }).click();
    const editor = page.getByRole("dialog");
    const sample = editor.getByRole("img", { name: "Sample of the theme" });
    const seen = async (what: string) => {
      // Each corner of it is on the screen, with nothing over it.
      const corners = await sample.evaluate((el) => {
        const { left, right, top, bottom } = el.getBoundingClientRect();
        return [left + 4, right - 4].flatMap((x) =>
          [top + 4, bottom - 4].map((y) => {
            const hit = document.elementFromPoint(x, y);
            return hit !== null && el.contains(hit);
          }),
        );
      });
      expect(corners, what).toEqual([true, true, true, true]);
    };
    for (const color of ["Background", "Surface", "Border", "Text", "Muted text", "Accent"]) {
      await editor.getByRole("radio", { name: color, exact: true }).check();
      await seen(color);
      for (const slider of ["Hue", "Saturation", "Lightness"]) {
        await editor.getByRole("slider", { name: slider }).focus();
        await page.keyboard.press("ArrowRight");
        await seen(`${color}, ${slider}`);
      }
      await editor.getByLabel("Hex code").fill("#808080");
      await expect(editor.getByLabel("Hex code")).toBeFocused();
      await seen(`${color}, Hex code`);
    }
    await editor.getByRole("button", { name: "Save theme" }).scrollIntoViewIfNeeded();
    await seen("scrolled to the end");
  });
