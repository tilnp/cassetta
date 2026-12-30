import { BUILT_IN } from "./builtin";
import { COLOR_NAMES } from "./colors";
import { hexOf, hslOf } from "./hsl";

describe("a color as hue, saturation and lightness", () => {
  it.each([
    ["#ff0000", 0, 100, 50],
    ["#00ff00", 120, 100, 50],
    ["#0000ff", 240, 100, 50],
    ["#ffffff", 0, 0, 100],
    ["#000000", 0, 0, 0],
    ["#808080", 0, 0, 50.2],
    ["#bf40bf", 300, 49.8, 50],
  ])("%s", (hex, h, s, l) => {
    const got = hslOf(hex);
    expect([got.h, got.s, got.l].map((v) => Math.round(v * 10) / 10)).toEqual([h, s, l]);
    expect(hexOf(got)).toBe(hex);
  });

  it("gives every color back as it was", () => {
    for (const { colors } of BUILT_IN)
      for (const name of COLOR_NAMES) expect(hexOf(hslOf(colors[name]))).toBe(colors[name]);
    for (let n = 0; n < 0x1000000; n += 4099) {
      const hex = `#${n.toString(16).padStart(6, "0")}`;
      expect(hexOf(hslOf(hex))).toBe(hex);
    }
  });

  it("takes the end of the hues for their start", () => {
    expect(hexOf({ h: 360, s: 100, l: 50 })).toBe("#ff0000");
  });
});
