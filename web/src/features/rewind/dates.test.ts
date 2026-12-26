import { expect, it } from "vitest";

import { dateText, lengthOf, percent } from "./dates";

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
  [0.994, "99%"],
  [0.996, "over 99%"], // something else was played too
  [1, "100%"],
])("%d of all is %s", (part, text) => {
  expect(percent(part)).toBe(text);
});

it.each([
  [0, "0 min"], // no listen says how long it is
  [20, "1 min"],
  [2520, "42 min"],
  [3600, "1 h"],
  [61482, "17 h 5 min"],
])("%d seconds are %s", (seconds, text) => {
  expect(lengthOf(seconds)).toBe(text);
});
