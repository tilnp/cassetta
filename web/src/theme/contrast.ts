// Colors as #rrggbb, and how well one reads on another (WCAG 2.2, contrast ratio). Shared by the app and the boot script, so it depends on nothing.

export const isHex = (v: unknown): v is string => typeof v === "string" && /^#[0-9a-f]{6}$/.test(v);

const channels = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));

// mix is a with t (0 to 1) of b in it.
export function mix(a: string, b: string, t: number): string {
  const to = channels(b);
  const mixed = channels(a).map((v, i) => Math.round(v + ((to[i] ?? v) - v) * t));
  return `#${mixed.map((v) => v.toString(16).padStart(2, "0")).join("")}`;
}

export function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = channels(hex).map((v) => {
    const c = v / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// contrast is from 1 (the same) to 21 (black and white).
export const contrast = (a: string, b: string) => ratio(luminance(a), luminance(b));

// ratio is the contrast of two luminances, for a caller that compares one color with many.
export const ratio = (x: number, y: number) => (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);

// blackOrWhite is the one that reads better on a color: always 4.58 : 1 or more.
export const blackOrWhite = (on: string) =>
  contrast("#ffffff", on) > contrast("#000000", on) ? "#ffffff" : "#000000";
