import { expect, it } from "vitest";

import { dateText, percent } from "./dates";

it.each([
  ["2025-03-14", "14 Mar 2025"],
  ["2025-W11", "Week 11, 2025"],
  ["2025-03", "March 2025"],
  [null, null],
])("%s is %s", (date, text) => {
  expect(dateText(date)).toBe(text);
});

it.each([
  [0, "0%"],
  [0.004, "under 1%"],
  [0.255, "26%"],
  [1, "100%"],
])("%d of all is %s", (part, text) => {
  expect(percent(part)).toBe(text);
});
