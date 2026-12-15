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

  // docs/design.md (Home, Top lists): the reference's 1 : 1 : 1.3 of the lists' width (two 24 px gaps out), rows of
  // 3 rem; from 1280 px the tracks' rows are a tenth of the lead's art (its column less its card's padding and
  // borders), the 8 px under it and four rows, so the three lists end level.
  it("the overview's columns are 1 : 1 : 1.3 and the tracks' rows level them", () => {
    const lists = /\[data-top-lists\]\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
    expect(lists).toMatch(/--row:\s*3rem;/);
    expect(lists).toMatch(/--lead:\s*calc\(\(100cqw - 3rem\) \/ 3\.3\);/);
    expect(lists).toMatch(
      /--track-row:\s*calc\(\(var\(--lead\) - 1\.5rem - 2px \+ 4 \* var\(--row\)\) \/ 10\);/,
    );
    const wide =
      /@media \(width >= 80rem\)\s*\{\s*\[data-top-lists\] \[data-geometry="top-tracks"\]\s*\{([^}]*)\}/.exec(
        css,
      )?.[1];
    expect(wide).toMatch(/--row:\s*var\(--track-row\);/);
  });

  // docs/design.md ("Show more"): a column is 1.18 × 0.24 = 0.2832 × the overview's content (--container-content,
  // max-w-content; 0.24 × 87.5 rem is the original 21 rem): 396.5 px at 1920 px, its rows about 67 px; the dialog
  // three columns, two 1.5 rem gaps
  // and its body's 2 × 1.25 rem padding wide. Where that is taller than the window allows with 2 rem above and below
  // (ten rows of (column + 0.5 rem) / 6 within the window less 4 rem, the header's 3.5 rem + 1 px and the padding),
  // the column is 0.6 of that height less 0.5 rem instead; at least 21 rem (a shorter window scrolls the body). The
  // component caps the dialog at the window less 4 rem. From 1024 px three equal columns of its body (a container),
  // every row a sixth of a column and the 8 px under the art, so the square and four rows are as tall as ten rows;
  // rows of 3 rem in one column.
  it("the dialog's columns are equal, 0.2832 × the content, fit the height, and level", () => {
    // Whitespace as one space, none inside parentheses: however the formatter wraps it.
    const dialog = (/\[data-top-dialog\]\s*\{([^}]*)\}/.exec(css)?.[1] ?? "")
      .replace(/\s+/g, " ")
      .replace(/\( /g, "(")
      .replace(/ \)/g, ")");
    expect(dialog).toMatch(/--row: 3rem;/);
    expect(dialog).toMatch(/--top-head: calc\(3\.5rem \+ 1px\);/);
    expect(dialog).toContain(
      "--top-column: max(21rem, min(0.2832 * var(--container-content), " +
        "0.6 * (100dvh - 4rem - var(--top-head) - 2.5rem) - 0.5rem));",
    );
    expect(dialog).toMatch(/--top-width: calc\(3 \* var\(--top-column\) \+ 5\.5rem\);/);
    const wide =
      /@media \(width >= 64rem\)\s*\{\s*\[data-top-dialog\] \[data-top-columns\]\s*\{([^}]*)\}/.exec(
        css,
      )?.[1];
    expect(wide).toMatch(/--row:\s*calc\(\(\(100cqw - 3rem\) \/ 3 \+ 0\.5rem\) \/ 6\);/);
    expect(css).not.toMatch(/--wide:/);
  });

  // docs/design.md (Ranked list rows, "Show more"): from 1024 px the dialog's rows are the overview's scaled up: the
  // thumbnail 0.8 × the row (2.5–4 rem), every other size the overview's × --row-rem, a rem of the overview's
  // 3.5 rem track row (the row clamped to 3.5–5 rem, so never smaller than the overview's). Set only there: the
  // overview and a phone use the classes' fallbacks.
  it("the dialog's rows scale their parts with the row", () => {
    const wide =
      /@media \(width >= 64rem\)\s*\{\s*\[data-top-dialog\] \[data-top-columns\]\s*\{([^}]*)\}/.exec(
        css,
      )?.[1] ?? "";
    expect(wide).toMatch(/--row-art:\s*clamp\(2\.5rem, 0\.8 \* var\(--row\), 4rem\);/);
    expect(wide).toMatch(/--row-rem:\s*calc\(clamp\(3\.5rem, var\(--row\), 5rem\) \/ 3\.5\);/);
    expect([...css.matchAll(/--row-(?:art|rem):/g)]).toHaveLength(2);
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
