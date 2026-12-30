// @vitest-environment node
import { DEFAULT_DARK } from "./builtin";
import { REFUSE, refusedColors, weakPairs } from "./check";
import { calculate, isDark, type Colors } from "./colors";
import { contrast, isHex, mix } from "./contrast";

// The colors of a theme of one's own (ADR-0035). The built-in ones are checked in src/styles/tokens.test.ts.
describe("contrast", () => {
  // The same table as in internal/domain/theme/theme_test.go: the browser and the server must agree on what is refused.
  it.each([
    ["#000000", "#ffffff", 21],
    ["#ffffff", "#ffffff", 1],
    ["#777777", "#ffffff", 4.478],
    ["#949494", "#ffffff", 3.033],
    ["#959595", "#ffffff", 2.995],
    ["#5fa8ff", "#111a2b", 7.0715],
    ["#ff0000", "#0000ff", 2.149],
  ])("of %s on %s is %d", (a, b, want) => {
    expect(contrast(a, b)).toBeCloseTo(want, 2);
    expect(contrast(b, a)).toBe(contrast(a, b));
  });

  it("mixes two colors", () => {
    expect(mix("#000000", "#ffffff", 0)).toBe("#000000");
    expect(mix("#000000", "#ffffff", 0.5)).toBe("#808080");
    expect(mix("#102030", "#ffffff", 1)).toBe("#ffffff");
  });

  it.each(["#fff", "#FFFFFF", "red", "#12345g", "#1234567", " #123456", "#123456\n", 1, null])(
    "takes %j for no color",
    (v) => {
      expect(isHex(v)).toBe(false);
    },
  );
});

it("a theme is dark when white reads better on its background", () => {
  expect(isDark("#000000")).toBe(true);
  expect(isDark("#757575")).toBe(true);
  expect(isDark("#777777")).toBe(false);
  expect(isDark("#ffffff")).toBe(false);
});

describe("a theme's weak pairs", () => {
  const theme = (change: Partial<Colors>): Colors => ({ ...DEFAULT_DARK.colors, ...change });

  it("are none in a theme that reads well", () => {
    expect(weakPairs(theme({}))).toEqual([]);
  });

  it("name what is hard to read, with its ratio", () => {
    const weak = weakPairs(theme({ mutedText: "#7a746c" }));
    expect(weak.map((w) => [w.color, w.on, w.refused])).toEqual([
      ["mutedText", "background", false],
      ["mutedText", "surface", false],
      ["mutedText", "hover", false],
    ]);
    expect(weak[0]?.ratio).toBeCloseTo(contrast("#7a746c", "#121110"), 5);
  });

  it("are refused when a text can't be read on the background or a surface", () => {
    expect(refusedColors(theme({ text: "#121110", accent: "#333333" }))).toEqual([
      "text",
      "accent",
    ]);
    expect(refusedColors(theme({ mutedText: "#1a1917" }))).toEqual(["mutedText"]);
  });
});

it("a status text can be read on a background that is far from the surface", () => {
  const colors = {
    background: "#1b1916",
    surface: "#8a8478",
    border: "#8a8478",
    text: "#ffffff",
    mutedText: "#ffffff",
    accent: "#ffffff",
  };
  expect(refusedColors(colors)).toEqual([]);
  const { danger, success, warning } = calculate(colors);
  for (const status of [danger, success, warning])
    for (const on of [colors.background, colors.surface])
      expect(contrast(status, on)).toBeGreaterThanOrEqual(REFUSE);
});

// Whatever six colors somebody picks: as long as the theme isn't refused, everything calculated from them can be read.
it("calculated colors keep their contrast in any theme that isn't refused", () => {
  let seed = 7;
  const random = () => (seed = (seed * 48271) % 2147483647) / 2147483647;
  const hex = () =>
    `#${[1, 2, 3]
      .map(() =>
        Math.floor(random() * 256)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")}`;
  // A text that can be read on both, if one is found soon.
  const text = (background: string, surface: string) => {
    for (let i = 0; i < 20; i++) {
      const c = hex();
      if (contrast(c, background) >= REFUSE && contrast(c, surface) >= REFUSE) return c;
    }
    return undefined;
  };
  let checked = 0;
  for (let i = 0; i < 20_000 && checked < 1_500; i++) {
    const [background, surface, border] = [hex(), hex(), hex()] as const;
    const [fg, mutedText, accent] = [1, 2, 3].map(() => text(background, surface));
    if (!fg || !mutedText || !accent) continue;
    const c: Colors = { background, surface, border, text: fg, mutedText, accent };
    expect(refusedColors(c)).toEqual([]);
    checked++;
    const t = calculate(c);
    const least = (a: string, b: string, min: number) => {
      if (contrast(a, b) < min) throw new Error(`${a} on ${b} in ${JSON.stringify(c)}`);
    };
    least(t["accent-fg"], t.accent, 4.5);
    // A status text reads as well as the theme's text does, up to 4.5 : 1.
    const page = [t.bg, t.surface];
    const reads = Math.min(4.5, ...page.map((on) => contrast(fg, on)));
    for (const status of [t.danger, t.success, t.warning])
      for (const on of page) least(status, on, reads);
    least(t.focus, t.bg, 3);
    least(t.focus, t.surface, 3);
    least(t["control-border"], t.surface, 3);
    least(t["heat-4"], t["heat-0"], 4.5);
    const ramp = [t["heat-1"], t["heat-2"], t["heat-3"], t["heat-4"]].map((h) =>
      contrast(h, t["heat-0"]),
    );
    for (let n = 1; n < ramp.length; n++)
      if ((ramp[n] ?? 0) <= (ramp[n - 1] ?? 0)) throw new Error(`ramp in ${JSON.stringify(c)}`);
  }
  expect(checked).toBe(1_500);
});
