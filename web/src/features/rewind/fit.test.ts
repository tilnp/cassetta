import { expect, test } from "vitest";

import { ems, fit, fits } from "./fit";

// Measured in DejaVu Sans, the widest font a system is likely to have, Verdana's twin: what is said here is never less.
test.each([
  ["1,163 plays", 6.49, 5.72],
  ["123,456", 4.56, 4.13],
  ["47 h 59 min", 6.63, 6.08],
  ["31 Dec 2025, 23:59", 10.6, 9.6],
])("%s is taken to be at least as wide as in a wide font", (text, semibold, regular) => {
  expect(ems(text)).toBeGreaterThanOrEqual(semibold);
  expect(ems(text)).toBeLessThan(semibold * 1.15);
  expect(ems(text, "regular")).toBeGreaterThanOrEqual(regular);
});

test("a figure's size is the largest one, or what its box has room for", () => {
  expect(fit("10%", "1.5rem")).toEqual({
    fontSize: `min(1.5rem, calc(100cqi / ${ems("10%").toFixed(2)}))`,
  });
  expect(fit("10%", "1.5rem", { width: "4rem" }).fontSize).toContain("calc(4rem / ");
});

test("a text fits a width at its size, or not", () => {
  expect(fits("back 20 Mar 2025", 0.75, 20)).toBe(true);
  expect(fits("back 20 Mar 2025", 0.75, 5)).toBe(false);
});
