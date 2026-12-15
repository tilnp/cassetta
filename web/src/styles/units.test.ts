// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// docs/design.md (Scale on large screens): every size is rem, so the whole app grows with the root font size, which
// is fluid: the browser's default up to a 1920 px wide window, then with the width to 4/3 of it from 2560 px.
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
  it("the root's font size is fluid: 100 % up to 1920 px, 4/3 from 2560 px", () => {
    const root = /html\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
    expect(root).toMatch(/font-size:\s*clamp\(100%,\s*100vw \/ 120,\s*400% \/ 3\)/);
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
