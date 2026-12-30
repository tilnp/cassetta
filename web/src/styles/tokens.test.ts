// @vitest-environment node
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { BUILT_IN, DEFAULT_DARK, DEFAULT_LIGHT } from "../theme/builtin";
import { calculate, isDark, TOKENS } from "../theme/colors";
import { contrast } from "../theme/contrast";

// ADR-0005, ADR-0035 and docs/design.md: design tokens are CSS variables that themes swap. Tailwind's own palette is switched
// off, so a color utility can only name a token; every token is a light-dark(light, dark) pair, the root's
// color-scheme picks one (the system's, or the viewer's choice in data-scheme), and the text pairs meet WCAG AA, in
// every built-in theme.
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
    // A status text is on a card, on the page itself (the custom range's error) or on a hovered button ("Delete theme").
    ...["danger", "success", "warning"].flatMap((status) =>
      ["bg", "surface", "surface-2"].map((on): [string, string, number] => [status, on, 4.5]),
    ),
    ["focus", "bg", 3],
    ["focus", "surface", 3],
    ["control-border", "surface", 3],
  ];
  // Every other built-in theme's tokens are calculated, but text and shade over art, which no theme sets.
  const art = [...light].filter(([name]) => name === "on-art" || name === "art-shade");
  const themes: [string, Map<string, string>, number][] = [
    ["light scheme", light, 4.5],
    ["dark scheme", dark, 4.5],
    ...BUILT_IN.filter((t) => t !== DEFAULT_LIGHT && t !== DEFAULT_DARK).map(
      (t): [string, Map<string, string>, number] => [
        `theme ${t.name}`,
        new Map([...Object.entries(calculate(t.colors, t.min)), ...art]),
        t.min ?? 4.5,
      ],
    ),
  ];
  for (const [scheme, tokens, text] of themes) {
    // Text over cover art (docs/design.md, Lead entry): the art is the same in both schemes, so its text and shade
    // are too: white on black, whatever the scheme.
    it(`on-art is white and art-shade black in the ${scheme}`, () => {
      expect(tokens.get("on-art")).toBe("#ffffff");
      expect(tokens.get("art-shade")).toBe("#000000");
    });
    // The heatmap's ramp (docs/design.md): each step further from heat-0 than the one before, so more plays always
    // read as more, and its ends 4.5:1 apart.
    it(`heat-0 to heat-4 form a ramp in the ${scheme}`, () => {
      const ramp = [0, 1, 2, 3, 4].map((i) => tokens.get(`heat-${String(i)}`) ?? "");
      const from0 = ramp.map((c) => contrast(c, ramp[0] ?? ""));
      for (let i = 1; i < ramp.length; i++) expect(from0[i]).toBeGreaterThan(from0[i - 1] ?? 0);
      expect(from0[4]).toBeGreaterThanOrEqual(4.5);
    });
    for (const [fg, bg, least] of pairs) {
      const min = least === 4.5 ? text : least; // a high contrast theme's texts reach 7 : 1
      it(`${fg} on ${bg} meets ${String(min)}:1 in the ${scheme}`, () => {
        expect(contrast(tokens.get(fg) ?? "", tokens.get(bg) ?? "")).toBeGreaterThanOrEqual(min);
      });
    }
  }

  // The defaults look as they did before themes (ADR-0035).
  it("keep the default colors", () => {
    expect(Object.fromEntries(declared)).toEqual({
      bg: "light-dark(#f6f4f0, #121110)",
      surface: "light-dark(#ffffff, #1a1917)",
      "surface-2": "light-dark(#eeebe5, #24221f)",
      fg: "light-dark(#1b1916, #f3efe9)",
      muted: "light-dark(#5b554e, #a39c93)",
      border: "light-dark(#e1dcd4, #2f2c28)",
      "control-border": "light-dark(#8a837a, #746c63)",
      accent: "light-dark(#b3410e, #ff8f57)",
      "accent-fg": "light-dark(#ffffff, #1b1208)",
      "accent-soft": "light-dark(#fbe6d9, #3a2518)",
      focus: "light-dark(#b3410e, #ff8f57)",
      danger: "light-dark(#b42318, #ff7f73)",
      success: "light-dark(#17723a, #5fd394)",
      warning: "light-dark(#8a5300, #f2c14e)",
      skeleton: "light-dark(#e7e2db, #2a2724)",
      "on-art": "light-dark(#ffffff, #ffffff)",
      "art-shade": "light-dark(#000000, #000000)",
      "heat-0": "light-dark(#e9e4dc, #26231f)",
      "heat-1": "light-dark(#f2c7a8, #53301c)",
      "heat-2": "light-dark(#e3925f, #8a4523)",
      "heat-3": "light-dark(#c9632b, #c7663a)",
      "heat-4": "light-dark(#a8400c, #ff8f57)",
    });
  });

  it("are all set by a theme, but those over art", () => {
    expect([...TOKENS, "on-art", "art-shade"].sort()).toEqual(declared.map(([n]) => n).sort());
  });

  it.each([
    [DEFAULT_LIGHT, light],
    [DEFAULT_DARK, dark],
  ])("have the six colors of $name", ({ colors }, tokens) => {
    expect(colors).toEqual({
      background: tokens.get("bg"),
      surface: tokens.get("surface"),
      border: tokens.get("border"),
      text: tokens.get("fg"),
      mutedText: tokens.get("muted"),
      accent: tokens.get("accent"),
    });
  });
});

describe("the built-in themes", () => {
  it("are listed in order, each light or dark by its background", () => {
    expect(BUILT_IN.map((t) => [t.id, t.name, isDark(t.colors.background)])).toEqual([
      ["default-light", "Default light", false],
      ["default-dark", "Default dark", true],
      ["midnight", "Midnight", true],
      ["violet", "Violet", true],
      ["moss", "Moss", true],
      ["rose", "Rose", true],
      ["graphite", "Graphite", true],
      ["sand", "Sand", false],
      ["mint", "Mint", false],
      ["high-contrast-light", "High contrast light", false],
      ["high-contrast-dark", "High contrast dark", true],
    ]);
  });
});

// ADR-0035: a color that isn't a token stays as it is when the theme changes.
describe("colors that no theme reaches", () => {
  const COLOR = /#[0-9a-f]{3,8}\b|\b(?:rgba?|hsla?|hwb|oklch|oklab|lab|lch|color)\([^)]*\)/gi;
  const withoutComments = (code: string) =>
    code.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|\s)\/\/.*/g, "");

  it("are in no component", () => {
    const files = readdirSync("src", { recursive: true, encoding: "utf8" })
      .map((f) => join("src", f))
      .filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$|\.d\.ts$/.test(f))
      .filter((f) => !/^src[\\/](theme|test)[\\/]/.test(f));
    expect(files.length).toBeGreaterThan(50);
    for (const f of files)
      expect(withoutComments(readFileSync(f, "utf8")).match(COLOR), f).toBeNull();
  });

  it("are only shadows and the shade behind a modal of a dark theme in the stylesheet", () => {
    const rest = withoutComments(css.replace(/--color-[a-z0-9-]+:[^;]+;/g, ""));
    expect(rest.match(COLOR)).toEqual([
      "rgb(0 0 0 / 0.24)",
      "rgb(0 0 0 / 0.12)",
      "rgb(0 0 0 / 0.6)",
    ]);
  });
});
