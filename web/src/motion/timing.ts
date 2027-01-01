export type Motion =
  "enter" | "card-step" | "count" | "square" | "square-step" | "square-last" | "quick";

// motionMs is one of the durations in ms. They all stand in styles/index.css (--motion-*), which sets them to 0 where nothing may move (reduced
// motion, forced colors); 0 also where there is no stylesheet (jsdom), so a test sees the final state unless it sets one.
export function motionMs(name: Motion): number {
  const value = getComputedStyle(document.documentElement).getPropertyValue(`--motion-${name}`);
  const [, n, unit] = /^\s*(\d*\.?\d+)(ms|s)\s*$/.exec(value) ?? []; // the build may write 900ms as .9s
  return n === undefined ? 0 : Number(n) * (unit === "s" ? 1000 : 1);
}

// moves says whether something that appears now is animated: not in a hidden tab, where nobody sees it.
export function moves(name: Motion): boolean {
  return document.visibilityState !== "hidden" && motionMs(name) > 0;
}
