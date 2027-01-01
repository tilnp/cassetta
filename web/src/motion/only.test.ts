// @vitest-environment node
import { readFileSync } from "node:fs";

// docs/design.md (Motion): every duration of an animation is a --motion-* token in the stylesheet, and nowhere else.
const css = readFileSync("src/styles/index.css", "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const code = Object.entries(
  import.meta.glob<string>(["../**/*.{ts,tsx}", "!../**/*.test.*", "!../test/**"], {
    query: "?raw",
    import: "default",
    eager: true,
  }),
).map(([path, text]) => [path, text.replace(/^\s*\/\/.*$/gm, "")] as const);

const tokens = (text: string) =>
  [...text.matchAll(/--motion-([a-z-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value]);

it("has each duration once, and 0 for each where nothing may move", () => {
  const still =
    /@media \(prefers-reduced-motion: reduce\), \(forced-colors: active\)\s*\{\s*:root\s*\{([^}]*)\}/.exec(
      css,
    );
  const without = tokens(still?.[1] ?? "");
  const usual = tokens(css.replace(still?.[0] ?? "", ""));
  expect(usual.map(([name]) => name)).toEqual([
    "enter",
    "card-step",
    "count",
    "square",
    "square-step",
    "square-last",
    "quick",
  ]);
  expect(without).toEqual(usual.map(([name]) => [name, "0ms"]));
});

it("names no duration beside an animation in the stylesheet", () => {
  const animations = [...css.matchAll(/animation(?:-duration|-delay)?:([^;]+);/g)].map((m) => m[1]);
  expect(animations.length).toBeGreaterThan(2);
  // The global rule for reduced motion is the only one.
  expect(animations.filter((a) => /\d(ms|s)\b/.test(a ?? ""))).toEqual([" 0.01ms !important"]);
});

it("names none in the code, which has one loop of frames", () => {
  expect(code.length).toBeGreaterThan(80);
  const found = code.filter(([, text]) =>
    /animationD(uration|elay)|\banimate-\[|requestAnimationFrame\(/.test(text),
  );
  expect(found.map(([path]) => path)).toEqual(["./counting.ts"]);
});
