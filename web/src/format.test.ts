import { formatCount, formatDateTime, formatDuration, formatWait } from "./format";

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

describe("formatDateTime", () => {
  it("shows the instant in the given zone", () => {
    expect(formatDateTime("2026-12-12T10:00:00Z", "UTC")).toBe("Dec 12, 2026, 10:00");
    expect(formatDateTime("2026-12-12T10:00:00Z", "Europe/Ljubljana")).toBe("Dec 12, 2026, 11:00");
  });
  it("falls back to the browser's zone for a zone it doesn't know", () => {
    expect(formatDateTime("2026-12-12T10:00:00Z", "Not/AZone")).toMatch(
      /^Dec 1[23], 2026, \d\d:\d\d$/,
    );
  });
});

describe("formatWait", () => {
  it.each([
    [1, "1 second"],
    [30, "30 seconds"],
    [89, "89 seconds"],
    [90, "2 minutes"],
    [540, "9 minutes"],
  ])("%d s is %s", (s, text) => {
    expect(formatWait(s)).toBe(text);
  });
});
