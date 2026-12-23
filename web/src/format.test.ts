import { formatCount, formatDateTime, formatWait } from "./format";

describe("formatCount", () => {
  it("groups thousands", () => {
    expect(formatCount(50240)).toBe("50,240");
    expect(formatCount(0)).toBe("0");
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
