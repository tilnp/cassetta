import { formatCount, formatDuration } from "./format";

describe("formatCount", () => {
  it("groups thousands", () => {
    expect(formatCount(66162)).toBe("66,162");
    expect(formatCount(0)).toBe("0");
  });
});

describe("formatDuration", () => {
  it.each([
    [0, "0 min"],
    [59 * 60_000, "59 min"],
    [90 * 60_000, "1 h 30 min"],
    [3 * 3_600_000, "3 h"],
    [125 * 3_600_000 + 59 * 60_000, "125 h"],
    [4_000 * 3_600_000, "4,000 h"],
  ])("%d ms is %s", (ms, text) => {
    expect(formatDuration(ms)).toBe(text);
  });
});
