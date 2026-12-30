import { blackOrWhite, contrast, luminance, mix, ratio } from "./contrast";

// A theme's six colors (ADR-0035). Every other color of the page is calculated from them.
export const COLOR_NAMES = [
  "background",
  "surface",
  "border",
  "text",
  "mutedText",
  "accent",
] as const;
export type ColorName = (typeof COLOR_NAMES)[number];
export type Colors = Record<ColorName, string>;

// The page's color tokens that a theme sets: --color-<token> in src/styles/index.css. on-art and art-shade aren't among them: the art is
// the same in every theme.
export const TOKENS = [
  "bg",
  "surface",
  "surface-2",
  "fg",
  "muted",
  "border",
  "control-border",
  "accent",
  "accent-fg",
  "accent-soft",
  "focus",
  "danger",
  "success",
  "warning",
  "skeleton",
  "heat-0",
  "heat-1",
  "heat-2",
  "heat-3",
  "heat-4",
] as const;
export type Token = (typeof TOKENS)[number];

// isDark: scrollbars and form fields are the browser's dark ones on it.
export const isDark = (background: string) => blackOrWhite(background) === "#ffffff";

const STEP = 0.02;

// toward is color, mixed with as much of to as it needs to reach min on the color under it.
function toward(color: string, to: string, on: string, min: number): string {
  for (let t = 0; t < 1; t += STEP) {
    const c = mix(color, to, t);
    if (contrast(c, on) >= min) return c;
  }
  return to;
}

// status is a status text's color, moved as little as it takes to read on every one of the grounds. Where they are too far apart for that, it reads on each at
// least as well as the theme's text, which is the last one tried.
function status(color: string, text: string, grounds: readonly string[], min: number): string {
  const under = grounds.map(luminance);
  const least = Array<number>(under.length).fill(min);
  const reads = (c: number, on: readonly number[]) =>
    under.every((g, i) => ratio(c, g) >= (on[i] ?? min));
  if (reads(luminance(color), least)) return color; // nearly always
  const asText = under.map((g) => Math.min(min, ratio(luminance(text), g)));
  let second: string | undefined;
  for (let t = STEP; t < 1; t += STEP)
    for (const to of ["#000000", "#ffffff", text]) {
      const c = mix(color, to, t);
      const l = luminance(c);
      if (reads(l, least)) return c;
      if (!second && reads(l, asText)) second = c;
    }
  return second ?? text;
}

// soft is the surface tinted with the accent, as far as both texts on it allow.
function soft({ surface, text, accent }: Colors, min: number): string {
  for (let t = 16; t > 0; t--) {
    const c = mix(surface, accent, t / 100);
    if (contrast(accent, c) >= min && contrast(text, c) >= min) return c;
  }
  return surface;
}

// between is the heatmap's step of a contrast to its first color, on the way to the last one. It is looked for from the last one: two colors of
// different hue may get lighter first and darker then on the way, and more plays must always read as more.
function between(first: string, last: string, ratio: number): string {
  for (let t = 1 - STEP; t > 0; t -= STEP) {
    const c = mix(first, last, t);
    if (contrast(c, first) <= ratio) return c;
  }
  return first;
}

// calculate is every token of a theme. min is the contrast that the calculated texts get: 4.5 (WCAG AA), or 7 for a high contrast theme.
export function calculate(colors: Colors, min = 4.5): Record<Token, string> {
  const { background, surface, border, text, mutedText, accent } = colors;
  const dark = isDark(background);
  const heat0 = mix(surface, text, dark ? 0.06 : 0.09);
  const heat4 = toward(accent, blackOrWhite(heat0), heat0, Math.min(min, 4.5) + 0.05);
  const step = (n: number) => between(heat0, heat4, contrast(heat4, heat0) ** (n / 4));
  const hover = mix(surface, text, dark ? 0.05 : 0.075);
  const says = (light: string, onDark: string) =>
    status(dark ? onDark : light, text, [background, surface, hover], min);
  const visible = Math.min(contrast(accent, background), contrast(accent, surface)) >= 3;
  return {
    bg: background,
    surface,
    "surface-2": hover,
    fg: text,
    muted: mutedText,
    border,
    "control-border": toward(border, text, surface, 3.2),
    accent,
    "accent-fg": blackOrWhite(accent),
    "accent-soft": soft(colors, min),
    focus: visible ? accent : text,
    danger: says("#b42318", "#ff7f73"),
    success: says("#17723a", "#5fd394"),
    warning: says("#8a5300", "#f2c14e"),
    skeleton: mix(surface, text, dark ? 0.08 : 0.1),
    "heat-0": heat0,
    "heat-1": step(1),
    "heat-2": step(2),
    "heat-3": step(3),
    "heat-4": heat4,
  };
}
