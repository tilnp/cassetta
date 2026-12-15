// @vitest-environment node
import { readFileSync } from "node:fs";

// ADR-0005 and docs/design.md: design tokens are CSS variables that themes swap. Tailwind's own palette is switched
// off, so a color utility can only name a token; every token is a light-dark(light, dark) pair, the root's
// color-scheme picks one (the system's, or the viewer's choice in data-scheme), and the text pairs meet WCAG AA.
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

const theme = block(/@theme\s*\{/);
const declared = [...theme.matchAll(/--color-([a-z0-9-]+):\s*([^;]+);/g)]
  .map((m) => [m[1] ?? "", (m[2] ?? "").trim()] as const)
  .filter(([name]) => name !== "*");

const pair = /^light-dark\(\s*(#[0-9a-f]{6})\s*,\s*(#[0-9a-f]{6})\s*\)$/i;
const light = new Map<string, string>();
const dark = new Map<string, string>();
for (const [name, value] of declared) {
  const m = pair.exec(value);
  if (m) {
    light.set(name, m[1] ?? "");
    dark.set(name, m[2] ?? "");
  }
}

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
    expect(theme).toMatch(/--color-\*:\s*initial;/);
  });

  it("are each a light-dark pair of #rrggbb colors", () => {
    expect(declared.length).toBeGreaterThan(5);
    for (const [name, value] of declared) expect(value, name).toMatch(pair);
  });

  it("follow the system by default and the viewer's choice in data-scheme", () => {
    expect(block(/:root\s*\{/)).toMatch(/color-scheme:\s*light dark;/);
    expect(block(/:root\[data-scheme="light"\]\s*\{/)).toMatch(/color-scheme:\s*light;/);
    expect(block(/:root\[data-scheme="dark"\]\s*\{/)).toMatch(/color-scheme:\s*dark;/);
  });

  // Text 4.5:1, large text and UI parts (borders of inputs, focus ring) 3:1.
  const pairs: [string, string, number][] = [
    ["fg", "bg", 4.5],
    ["fg", "surface", 4.5],
    ["fg", "surface-2", 4.5],
    ["fg", "accent-soft", 4.5],
    ["muted", "bg", 4.5],
    ["muted", "surface", 4.5],
    ["muted", "surface-2", 4.5],
    ["accent", "bg", 4.5],
    ["accent", "surface", 4.5],
    ["accent", "surface-2", 4.5], // the listening time's figure on its button's hover
    ["accent", "accent-soft", 4.5],
    ["accent-fg", "accent", 4.5],
    ["danger", "surface", 4.5],
    ["success", "surface", 4.5],
    ["warning", "surface", 4.5],
    ["focus", "bg", 3],
    ["focus", "surface", 3],
    ["control-border", "surface", 3],
  ];
  for (const [scheme, tokens] of [
    ["light", light],
    ["dark", dark],
  ] as const) {
    // Text over cover art (docs/design.md, Lead entry): the art is the same in both schemes, so its text and shade
    // are too: white on black, whatever the scheme.
    it(`on-art is white and art-shade black in the ${scheme} scheme`, () => {
      expect(tokens.get("on-art")).toBe("#ffffff");
      expect(tokens.get("art-shade")).toBe("#000000");
    });
    // The heatmap's ramp (docs/design.md): each step further from heat-0 than the one before, so more plays always
    // read as more, and its ends 4.5:1 apart.
    it(`heat-0 to heat-4 form a ramp in the ${scheme} scheme`, () => {
      const ramp = [0, 1, 2, 3, 4].map((i) => tokens.get(`heat-${String(i)}`) ?? "");
      const from0 = ramp.map((c) => contrast(c, ramp[0] ?? ""));
      for (let i = 1; i < ramp.length; i++) expect(from0[i]).toBeGreaterThan(from0[i - 1] ?? 0);
      expect(from0[4]).toBeGreaterThanOrEqual(4.5);
    });
    for (const [fg, bg, min] of pairs) {
      it(`${fg} on ${bg} meets ${String(min)}:1 in the ${scheme} scheme`, () => {
        expect(contrast(tokens.get(fg) ?? "", tokens.get(bg) ?? "")).toBeGreaterThanOrEqual(min);
      });
    }
  }
});
