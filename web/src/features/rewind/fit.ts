// The page is set in the system's font, and one is up to a fifth wider than another: how much room a text takes is taken from the widest
// one a system is likely to have (DejaVu Sans, Verdana), so a figure is never cut in any (docs/design.md, Rewind).

type Weight = "regular" | "semibold";

const NARROW = /[\s,.:·ijl|]/;
const WIDE = /[mwMW%]/;

// ems is how wide a text is at most, in its font size.
export function ems(text: string, weight: Weight = "semibold"): number {
  const all = Array.from(text).reduce(
    (sum, c) => sum + (NARROW.test(c) ? 0.4 : WIDE.test(c) ? 1.05 : 0.72),
    0,
  );
  return weight === "regular" ? all * 0.91 : all;
}

// fit is the style of a figure on one line: its size, or as much of it as there is room for in width, its container's (@container)
// unless said otherwise.
export function fit(
  text: string,
  size: string,
  { width = "100cqi", weight }: { width?: string; weight?: Weight } = {},
): { fontSize: string } {
  return { fontSize: `min(${size}, calc(${width} / ${ems(text, weight).toFixed(2)}))` };
}

// fits says whether a text in the regular weight has room on one line; all in rem.
export function fits(text: string, size: number, width: number): boolean {
  return ems(text, "regular") * size <= width;
}
