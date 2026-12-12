// @vitest-environment node
import { readFileSync } from "node:fs";

// ADR-0005: design tokens are CSS variables that themes swap. Tailwind's own palette is switched off, so a color
// utility can only name a token; every token has a value in both schemes, and the text pairs meet WCAG AA.
const css = readFileSync("src/styles/index.css", "utf8");

function block(start: RegExp): string {
  const m = start.exec(css);
  if (!m) throw new Error(`no block ${start.source}`);
  let depth = 0;
  for (let i = m.index + m[0].length - 1; i < css.length; i++) {
    if (css[i] === "{") depth++;
    if (css[i] === "}" && --depth === 0) return css.slice(m.index + m[0].length, i);
  }
  throw new Error("unterminated block");
}

function colors(body: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of body.matchAll(/--color-([a-z0-9-]+):\s*([^;]+);/g))
    out.set(m[1] ?? "", (m[2] ?? "").trim());
  return out;
}

const light = colors(block(/@theme\s*\{/));
const dark = colors(block(/@media \(prefers-color-scheme: dark\)\s*\{/));
light.delete("*");

function luminance(hex: string): number {
  const v = /^#([0-9a-f]{6})$/i.exec(hex)?.[1];
  if (v === undefined) throw new Error(`not a #rrggbb color: ${hex}`);
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(v.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

describe("design tokens", () => {
  it("switch off Tailwind's default palette", () => {
    expect(block(/@theme\s*\{/)).toMatch(/--color-\*:\s*initial;/);
  });

  it("define every color in both schemes", () => {
    expect(light.size).toBeGreaterThan(5);
    expect([...dark.keys()].sort()).toEqual([...light.keys()].sort());
  });

  // Text 4.5:1, large text and UI parts (borders of inputs, focus ring) 3:1.
  const pairs: [string, string, number][] = [
    ["fg", "bg", 4.5],
    ["fg", "surface", 4.5],
    ["fg", "surface-2", 4.5],
    ["muted", "bg", 4.5],
    ["muted", "surface", 4.5],
    ["accent", "bg", 4.5],
    ["accent", "surface", 4.5],
    ["accent-fg", "accent", 4.5],
    ["danger", "surface", 4.5],
    ["success", "surface", 4.5],
    ["warning", "surface", 4.5],
    ["focus", "bg", 3],
    ["control-border", "surface", 3],
  ];
  for (const [scheme, tokens] of [
    ["light", light],
    ["dark", dark],
  ] as const) {
    for (const [fg, bg, min] of pairs) {
      it(`${fg} on ${bg} meets ${String(min)}:1 in the ${scheme} scheme`, () => {
        expect(contrast(tokens.get(fg) ?? "", tokens.get(bg) ?? "")).toBeGreaterThanOrEqual(min);
      });
    }
  }
});
