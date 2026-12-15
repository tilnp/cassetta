// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// docs/design.md (Scale on large screens): every size is rem, so a viewer's larger default font size reaches every
// part; the root is that default at every width, and a large screen gets a wider content, not bigger type.
const css = readFileSync("src/styles/index.css", "utf8");

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const path = join(dir, e.name);
    if (e.isDirectory()) return sources(path);
    return /\.tsx?$/.test(e.name) && !/\.test\.tsx?$/.test(e.name) && !e.name.endsWith(".d.ts")
      ? [path]
      : [];
  });
}

describe("sizes in rem", () => {
  it("the root's font size is the browser's default at every width", () => {
    const root = /html\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
    expect(root).toMatch(/font-size:\s*100%;/);
    expect(root).not.toMatch(/vw|clamp/);
  });

  it("the content grows by an eighth of the width past 1920 px, to 92.5 rem", () => {
    expect(css).toMatch(
      /--container-content:\s*clamp\(87\.5rem,\s*87\.5rem \+ \(100vw - 120rem\) \/ 8,\s*92\.5rem\);/,
    );
  });

  // docs/design.md (Home, Top lists): the row grows with the lists' width from 1,336 px; the artists' and albums'
  // columns are six rows less the 8 px under the art, plus their card's padding (2 × 1 rem) and borders (2 × 1 px).
  it("the overview's rows follow the lists' width and set the lead columns", () => {
    const lists = /\[data-top-lists\]\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
    expect(lists).toMatch(/--row:\s*max\(3rem,\s*3\.59cqw\);/);
    expect(lists).toMatch(/--lead:\s*calc\(6 \* var\(--row\) \+ 1\.5rem \+ 2px\);/);
  });

  // docs/design.md ("Show more"): the dialog's rows are 3 rem; its first column six rows less the 8 px under the art.
  it("the dialog's first column is six rows less the gap under the art", () => {
    const columns = /\[data-top-columns\]\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
    expect(columns).toMatch(/--row:\s*3rem;/);
    expect(columns).toMatch(/--lead:\s*calc\(6 \* var\(--row\) - 0\.5rem\);/);
  });

  it("the radii are rem", () => {
    const radii = [...css.matchAll(/--radius-[a-z0-9]+:\s*([^;]+);/g)].map((m) => m[1]);
    expect(radii.length).toBeGreaterThan(0);
    for (const r of radii) expect(r).toMatch(/^[\d.]+rem$/);
  });

  // An arbitrary Tailwind value in px (text-[13px], min-h-[480px]) would stay put while the rest grows.
  it("no component sizes anything in px", () => {
    const found: string[] = [];
    for (const file of sources("src")) {
      const text = readFileSync(file, "utf8");
      for (const m of text.matchAll(/[\w:-]*\[[^\]\s"'`]*\d(?:\.\d+)?px[^\]\s"'`]*\]/g))
        found.push(`${file}: ${m[0]}`);
    }
    expect(found).toEqual([]);
  });
});
