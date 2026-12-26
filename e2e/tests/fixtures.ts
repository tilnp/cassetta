import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";

import { test as base, type Page } from "@playwright/test";

// The page uses the system's font (docs/design.md, Typography), so how wide a text is depends on the machine. Tests of what fits are
// tagged LAYOUT: a wider text could change their outcome, because it is cut, wraps, scrolls or makes its box larger. A test of fixed sizes,
// of places or of behaviour isn't (config.test.ts). The tagged ones run twice: with the machine's font, and in a project of their own (playwright.config.ts) with a wide one that
// is the same everywhere, DejaVu Sans, about a tenth wider than most systems' fonts. It is only for tests, never in the image.
export const LAYOUT = { tag: "@layout" };

export interface Fonts {
  wideFont: boolean;
}

const WIDE = "E2E Wide";

const fonts = join(
  dirname(createRequire(import.meta.url).resolve("dejavu-fonts-ttf/package.json")),
  "ttf",
);

// widen gives every document the page opens the wide font, before its first layout: from memory, so neither a request nor the CSP is
// in between.
async function widen(page: Page): Promise<void> {
  const faces = [
    ["400 500", "DejaVuSans.ttf"],
    ["600 700", "DejaVuSans-Bold.ttf"],
  ].map(([weight = "", file = ""]) => ({
    weight,
    data: readFileSync(join(fonts, file)).toString("base64"),
  }));
  await page.addInitScript(
    ({ name, faces }) => {
      for (const { weight, data } of faces) {
        const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
        document.fonts.add(new FontFace(name, bytes, { weight }));
      }
      const sheet = new CSSStyleSheet();
      sheet.replaceSync(`* { font-family: "${name}", sans-serif !important }`);
      document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
    },
    { name: WIDE, faces },
  );
}

export const test = base.extend<Fonts>({
  wideFont: [false, { option: true }],
  page: async ({ page, wideFont }, use) => {
    if (wideFont) await widen(page);
    await use(page);
  },
});
