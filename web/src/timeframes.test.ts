import type { Schemas } from "./api/client";
import {
  apiQuery,
  canStepNext,
  defaultTimeframe,
  isoWeek,
  monthRange,
  parseTimeframe,
  pickerRowInAddress,
  step,
  timeframeLabel,
  timeframeSearch,
  type Timeframe,
} from "./timeframes";

const ALL: Schemas["TimeframeKind"][] = [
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
    topListLimit: 500,
    today: "2026-12-13",
    ...over,
  };
}

const guest = (timeframes: Schemas["TimeframeKind"][]) =>
  viewer({ timeframes, heatmap: false, customRangeWholeMonths: true });

const parse = (search: string, v = viewer()) => parseTimeframe(new URLSearchParams(search), v);

describe("defaultTimeframe", () => {
  it("is the current month, else the current year, else all time, else the viewer's first kind", () => {
    expect(defaultTimeframe(viewer())).toEqual({ kind: "month", anchor: "2026-12" });
    expect(defaultTimeframe(guest(["year", "all-time"]))).toEqual({ kind: "year", anchor: "2026" });
    expect(defaultTimeframe(guest(["all-time", "day"]))).toEqual({ kind: "all-time" });
    expect(defaultTimeframe(guest(["last-30-days", "week"]))).toEqual({ kind: "last-30-days" });
    expect(defaultTimeframe(guest(["week"]))).toEqual({ kind: "week", anchor: "2026-W50" });
    expect(defaultTimeframe(guest(["day"]))).toEqual({ kind: "day", anchor: "2026-12-13" });
  });

  it("is this month as a custom range when custom is all a viewer has", () => {
    expect(defaultTimeframe(guest(["custom"]))).toEqual({
      kind: "custom",
      from: "2026-12-01",
      to: "2026-12-31",
    });
  });

  it("is null when the viewer may use no kind", () => {
    expect(defaultTimeframe(guest([]))).toBeNull();
  });
});

describe("parseTimeframe", () => {
  it("reads each kind from the address", () => {
    expect(parse("timeframe=last-7-days")).toEqual({ kind: "last-7-days" });
    expect(parse("timeframe=all-time")).toEqual({ kind: "all-time" });
    expect(parse("timeframe=day&anchor=2025-03-14")).toEqual({ kind: "day", anchor: "2025-03-14" });
    expect(parse("timeframe=week&anchor=2025-W09")).toEqual({ kind: "week", anchor: "2025-W09" });
    expect(parse("timeframe=month&anchor=2025-03")).toEqual({ kind: "month", anchor: "2025-03" });
    expect(parse("timeframe=year&anchor=2025")).toEqual({ kind: "year", anchor: "2025" });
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

  it("takes the current period for an anchored kind without an anchor", () => {
    expect(parse("timeframe=week")).toEqual({ kind: "week", anchor: "2026-W50" });
    expect(parse("timeframe=year")).toEqual({ kind: "year", anchor: "2026" });
  });

  it("falls back to the default for nothing, an unknown kind or a malformed value", () => {
    const month = { kind: "month", anchor: "2026-12" };
    for (const search of [
      "",
      "timeframe=decade",
      "timeframe=day&anchor=2025-02-29",
      "timeframe=week&anchor=2025-W53",
      "timeframe=month&anchor=2025-13",
      "timeframe=year&anchor=0000",
      "timeframe=year&anchor=12345",
      "timeframe=custom&from=2025-03-05",
      "timeframe=custom&from=2025-04-02&to=2025-03-05",
      "timeframe=custom&from=2025-02-30&to=2025-03-05",
    ])
      expect(parse(search), search).toEqual(month);
  });

  it("falls back to the default for a kind the viewer may not use", () => {
    expect(parse("timeframe=day&anchor=2025-03-14", guest(["year", "month"]))).toEqual({
      kind: "month",
      anchor: "2026-12",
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

  it("knows ISO week 53 exists in some years", () => {
    expect(parse("timeframe=week&anchor=2026-W53")).toEqual({ kind: "week", anchor: "2026-W53" });
  });
});

describe("pickerRowInAddress", () => {
  it("guesses from the address alone which row the picker will show under its kinds", () => {
    const at = (q: string) => pickerRowInAddress(new URLSearchParams(q));
    expect(at("")).toBe("stepper"); // the default is the current month for whoever may use it
    expect(at("timeframe=year&anchor=2023")).toBe("stepper");
    expect(at("timeframe=nonsense")).toBe("stepper");
    expect(at("timeframe=all-time")).toBeNull();
    expect(at("timeframe=last-7-days")).toBeNull();
    expect(at("timeframe=custom")).toBe("custom");
    expect(at("timeframe=custom&from=2025-03-01&to=2025-03-31")).toBe("custom");
  });
});

describe("isoWeek", () => {
  it("names the ISO week of a day, across year ends", () => {
    expect(isoWeek("2026-12-13")).toBe("2026-W50");
    expect(isoWeek("2027-01-01")).toBe("2026-W53");
    expect(isoWeek("2024-12-30")).toBe("2025-W01");
    expect(isoWeek("2021-01-03")).toBe("2020-W53");
  });
});

describe("step and canStepNext", () => {
  const tf = (t: Timeframe) => t;

  it("moves an anchored timeframe by one period, across year ends", () => {
    expect(step(tf({ kind: "day", anchor: "2026-01-01" }), -1)).toEqual({
      kind: "day",
      anchor: "2025-12-31",
    });
    expect(step(tf({ kind: "day", anchor: "2024-02-28" }), 1)).toEqual({
      kind: "day",
      anchor: "2024-02-29",
    });
    expect(step(tf({ kind: "week", anchor: "2026-W53" }), 1)).toEqual({
      kind: "week",
      anchor: "2027-W01",
    });
    expect(step(tf({ kind: "week", anchor: "2027-W01" }), -1)).toEqual({
      kind: "week",
      anchor: "2026-W53",
    });
    expect(step(tf({ kind: "month", anchor: "2026-01" }), -1)).toEqual({
      kind: "month",
      anchor: "2025-12",
    });
    expect(step(tf({ kind: "year", anchor: "2026" }), 1)).toEqual({ kind: "year", anchor: "2027" });
  });

  it("stops next at the current period, and previous at year 1", () => {
    const today = "2026-12-13";
    expect(canStepNext({ kind: "month", anchor: "2026-12" }, today)).toBe(false);
    expect(canStepNext({ kind: "month", anchor: "2026-11" }, today)).toBe(true);
    expect(canStepNext({ kind: "week", anchor: "2026-W50" }, today)).toBe(false);
    expect(canStepNext({ kind: "week", anchor: "2026-W49" }, today)).toBe(true);
    expect(canStepNext({ kind: "day", anchor: "2026-12-13" }, today)).toBe(false);
    expect(canStepNext({ kind: "year", anchor: "2025" }, today)).toBe(true);
    expect(step({ kind: "year", anchor: "0001" }, -1)).toEqual({ kind: "year", anchor: "0001" });
  });
});

describe("timeframeLabel", () => {
  it("names each kind", () => {
    expect(timeframeLabel({ kind: "last-7-days" })).toBe("Last 7 days");
    expect(timeframeLabel({ kind: "all-time" })).toBe("All time");
    expect(timeframeLabel({ kind: "day", anchor: "2026-12-13" })).toBe("Sun, 13 Dec 2026");
    expect(timeframeLabel({ kind: "week", anchor: "2026-W50" })).toBe("Week 50, 2026");
    expect(timeframeLabel({ kind: "month", anchor: "2026-12" })).toBe("December 2026");
    expect(timeframeLabel({ kind: "year", anchor: "2026" })).toBe("2026");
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
    expect(timeframeSearch({ kind: "month", anchor: "2026-12" })).toBe(
      "timeframe=month&anchor=2026-12",
    );
    expect(timeframeSearch({ kind: "all-time" })).toBe("timeframe=all-time");
    expect(timeframeSearch({ kind: "custom", from: "2025-03-01", to: "2025-05-31" })).toBe(
      "timeframe=custom&from=2025-03-01&to=2025-05-31",
    );
    expect(apiQuery({ kind: "week", anchor: "2026-W50" })).toEqual({
      timeframe: "week",
      anchor: "2026-W50",
    });
    expect(apiQuery({ kind: "custom", from: "2025-03-01", to: "2025-05-31" })).toEqual({
      timeframe: "custom",
      from: "2025-03-01",
      to: "2025-05-31",
    });
  });
});
