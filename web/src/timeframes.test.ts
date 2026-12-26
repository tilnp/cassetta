import type { Schemas } from "./api/client";
import {
  apiQuery,
  defaultTimeframe,
  monthRange,
  overviewKinds,
  parseTimeframe,
  timeframeLabel,
  timeframeSearch,
} from "./timeframes";

const ALL: Schemas["TimeframeKind"][] = [
  "last-24-hours",
  "last-7-days",
  "last-30-days",
  "last-365-days",
  "day",
  "week",
  "month",
  "year",
  "custom",
  "all-time",
];

function viewer(over: Partial<Schemas["Viewer"]> = {}): Schemas["Viewer"] {
  return {
    timeframes: ALL,
    heatmap: true,
    customRangeWholeMonths: false,
    rewind: [],
    topListLimit: 500,
    today: "2026-12-13",
    ...over,
  };
}

const guest = (timeframes: Schemas["TimeframeKind"][]) =>
  viewer({ timeframes, heatmap: false, customRangeWholeMonths: true });

const parse = (search: string, v = viewer()) => parseTimeframe(new URLSearchParams(search), v);

describe("overviewKinds", () => {
  it("are the viewer's rolling kinds, all time and custom, in the picker's order, with their labels", () => {
    expect(overviewKinds(viewer()).map(([k, label, long]) => `${k} ${label} ${long}`)).toEqual([
      "last-24-hours Day Last 24 hours",
      "last-7-days Week Last 7 days",
      "last-30-days Month Last 30 days",
      "last-365-days Year Last 365 days",
      "all-time All All time",
      "custom Custom Custom range",
    ]);
    expect(
      overviewKinds(guest(["all-time", "month", "year", "last-30-days"])).map(([k]) => k),
    ).toEqual(["last-30-days", "all-time"]);
  });
});

describe("defaultTimeframe", () => {
  it("is Month (the last 30 days), else Year, else All, else the viewer's first overview kind", () => {
    expect(defaultTimeframe(viewer())).toEqual({ kind: "last-30-days" });
    expect(defaultTimeframe(guest(["last-365-days", "all-time"]))).toEqual({
      kind: "last-365-days",
    });
    expect(defaultTimeframe(guest(["all-time", "last-7-days"]))).toEqual({ kind: "all-time" });
    expect(defaultTimeframe(guest(["last-7-days", "last-24-hours"]))).toEqual({
      kind: "last-24-hours",
    });
  });

  it("never is a calendar kind: those are Rewind's", () => {
    expect(defaultTimeframe(guest(["month", "year", "week", "day"]))).toBeNull();
    expect(defaultTimeframe(guest(["month", "last-7-days"]))).toEqual({ kind: "last-7-days" });
  });

  it("is this month as a custom range when custom is all a viewer has", () => {
    expect(defaultTimeframe(guest(["custom"]))).toEqual({
      kind: "custom",
      from: "2026-12-01",
      to: "2026-12-31",
    });
  });

  it("is null when the viewer may use no overview kind", () => {
    expect(defaultTimeframe(guest([]))).toBeNull();
  });
});

describe("parseTimeframe", () => {
  it("reads each overview kind from the address", () => {
    expect(parse("timeframe=last-24-hours")).toEqual({ kind: "last-24-hours" });
    expect(parse("timeframe=last-7-days")).toEqual({ kind: "last-7-days" });
    expect(parse("timeframe=last-365-days")).toEqual({ kind: "last-365-days" });
    expect(parse("timeframe=all-time")).toEqual({ kind: "all-time" });
    expect(parse("timeframe=custom&from=2025-03-05&to=2025-04-02")).toEqual({
      kind: "custom",
      from: "2025-03-05",
      to: "2025-04-02",
    });
  });

  it("takes this month for a custom range without its days", () => {
    expect(parse("timeframe=custom")).toEqual({
      kind: "custom",
      from: "2026-12-01",
      to: "2026-12-31",
    });
  });

  it("falls back to the default for nothing, an unknown or calendar kind, or a malformed value", () => {
    const month = { kind: "last-30-days" };
    for (const search of [
      "",
      "timeframe=decade",
      "timeframe=day&anchor=2025-03-14",
      "timeframe=week",
      "timeframe=month&anchor=2025-03",
      "timeframe=year&anchor=2025",
      "timeframe=custom&from=2025-03-05",
      "timeframe=custom&from=2025-04-02&to=2025-03-05",
      "timeframe=custom&from=2025-02-30&to=2025-03-05",
    ])
      expect(parse(search), search).toEqual(month);
  });

  it("falls back to the default for a kind the viewer may not use", () => {
    expect(parse("timeframe=last-7-days", guest(["last-365-days", "last-30-days"]))).toEqual({
      kind: "last-30-days",
    });
  });

  it("keeps a guest's custom range only when it is whole calendar months", () => {
    const g = guest(["custom", "all-time"]);
    expect(parse("timeframe=custom&from=2024-02-01&to=2024-02-29", g)).toEqual({
      kind: "custom",
      from: "2024-02-01",
      to: "2024-02-29",
    });
    expect(parse("timeframe=custom&from=2024-02-02&to=2024-02-29", g)).toEqual({
      kind: "all-time",
    });
    expect(parse("timeframe=custom&from=2024-02-01&to=2024-02-28", g)).toEqual({
      kind: "all-time",
    });
  });
});

describe("timeframeLabel", () => {
  it("names each kind", () => {
    expect(timeframeLabel({ kind: "last-24-hours" })).toBe("Last 24 hours");
    expect(timeframeLabel({ kind: "last-7-days" })).toBe("Last 7 days");
    expect(timeframeLabel({ kind: "all-time" })).toBe("All time");
    expect(timeframeLabel({ kind: "custom", from: "2025-03-01", to: "2025-05-31" })).toBe(
      "1 Mar 2025 – 31 May 2025",
    );
  });
});

describe("monthRange", () => {
  it("covers whole months, from the first month's first day to the last month's last", () => {
    expect(monthRange("2025-03", "2025-05")).toEqual({ from: "2025-03-01", to: "2025-05-31" });
    expect(monthRange("2024-02", "2024-02")).toEqual({ from: "2024-02-01", to: "2024-02-29" });
    expect(monthRange("2025-02", "2025-02")).toEqual({ from: "2025-02-01", to: "2025-02-28" });
  });
});

describe("timeframeSearch and apiQuery", () => {
  it("write the address and the API's query", () => {
    expect(timeframeSearch({ kind: "last-24-hours" })).toBe("timeframe=last-24-hours");
    expect(timeframeSearch({ kind: "all-time" })).toBe("timeframe=all-time");
    expect(timeframeSearch({ kind: "custom", from: "2025-03-01", to: "2025-05-31" })).toBe(
      "timeframe=custom&from=2025-03-01&to=2025-05-31",
    );
    expect(apiQuery({ kind: "last-7-days" })).toEqual({ timeframe: "last-7-days" });
    expect(apiQuery({ kind: "custom", from: "2025-03-01", to: "2025-05-31" })).toEqual({
      timeframe: "custom",
      from: "2025-03-01",
      to: "2025-05-31",
    });
  });
});
