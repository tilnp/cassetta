import { expect } from "@playwright/test";

import { LAYOUT, test } from "./fixtures";

// Without it a font that didn't load would let every layout test pass with the machine's own.
test("the layout tests' wide font is the one the page is set in", LAYOUT, async ({ page }) => {
  await page.goto("/");
  const widths = await page.getByRole("main").evaluate((main) =>
    [400, 500, 600, 700].map((weight) => {
      const line = document.createElement("span");
      line.textContent = "0000000000";
      line.style.cssText = `position: absolute; font-size: 100px; font-weight: ${String(weight)}; letter-spacing: 0`;
      main.append(line);
      const { width } = line.getBoundingClientRect();
      line.remove();
      return Math.round(width / 10); // a browser may round each letter's width
    }),
  );
  expect(widths).toEqual([64, 64, 70, 70]); // DejaVu Sans' digits, and its bold ones
});
