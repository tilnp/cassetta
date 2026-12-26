import { describe, expect, it } from "vitest";

import type { Schemas } from "../../api/client";
import {
  heard,
  landing,
  nearest,
  parsePeriod,
  periodOf,
  periodOfDay,
  periodRange,
  periodTitle,
  status,
  step,
  switchKind,
  upcomingText,
  weeksByMonth,
  type Offer,
  type RewindKind,
} from "./periods";

function offer(kind: RewindKind, over: Partial<Offer> = {}): Offer {
  const span: Record<RewindKind, [string, string]> = {
    year: ["2019", "2025"],
    month: ["2019-04", "2026-11"],
    week: ["2019-W14", "2026-W51"],
    "all-time": ["all", "all"],
  };
  const upcoming: Record<RewindKind, Schemas["RewindUpcoming"] | null> = {
    year: { address: "2026", availableOn: "2026-12-25" },
    month: { address: "2026-12", availableOn: "2027-01-01" },
    week: { address: "2026-W52", availableOn: "2026-12-28" },
    "all-time": null,
  };
  const [from, to] = span[kind];
  return { kind, from, to, preview: false, heard: [], upcoming: upcoming[kind], ...over };
}

const all = [offer("all-time"), offer("year"), offer("month"), offer("week")];

describe("parsePeriod", () => {
  it.each([
    ["2025", "year", "2025-01-01", "2025-12-31"],
    ["2025-02", "month", "2025-02-01", "2025-02-28"],
    ["2024-02", "month", "2024-02-01", "2024-02-29"],
    ["2025-W01", "week", "2024-12-30", "2025-01-05"],
    ["2025-W14", "week", "2025-03-31", "2025-04-06"],
    ["2026-W53", "week", "2026-12-28", "2027-01-03"],
  ])("reads %s", (address, kind, first, last) => {
    expect(parsePeriod(address)).toEqual({ address, kind, first, last });
  });

  it("reads all time, which has no days", () => {
    expect(parsePeriod("all")).toEqual({
      address: "all",
      kind: "all-time",
      first: null,
      last: null,
    });
  });

  it.each([
    "",
    "0000",
    "25",
    "2025-13",
    "2025-00",
    "2025-3",
    "2025-W00",
    "2025-W53", // 2025 has 52 weeks
    "2025-w14",
    "2025-W1",
    "0001-W00",
    "9999-W52", // ends in the year 10000
    "2025-03-14", // there is no day
    "All",
    "2025 ",
  ])("refuses %j", (address) => {
    expect(parsePeriod(address)).toBeNull();
  });
});

describe("periodOf", () => {
  it.each([
    ["year", "2025-12-31", "2025"],
    ["month", "2025-12-31", "2025-12"],
    ["week", "2025-12-31", "2026-W01"], // the week of its Thursday, 1 January
    ["week", "2027-01-03", "2026-W53"],
    ["week", "2024-12-30", "2025-W01"],
    ["all-time", "2025-12-31", "all"],
  ] as const)("the %s of %s is %s", (kind, day, address) => {
    expect(periodOf(kind, day).address).toBe(address);
  });
});

describe("labels", () => {
  it.each([
    ["2025", "2025", null],
    ["2025-03", "March 2025", null],
    ["2025-W14", "Week 14, 2025", "31 Mar – 6 Apr"],
    ["2025-W11", "Week 11, 2025", "10 – 16 Mar"],
    ["2026-W01", "Week 1, 2026", "29 Dec 2025 – 4 Jan 2026"],
    ["all", "All time", null],
  ])("%s is %s", (address, title, range) => {
    const p = parsePeriod(address);
    expect(p && periodTitle(p)).toBe(title);
    expect(p && periodRange(p)).toBe(range);
  });
});

describe("weeksByMonth", () => {
  it.each([
    ["2025", 52, "2024-12-30", "2025-12-28"],
    ["2026", 53, "2025-12-29", "2027-01-03"],
  ])("has the weeks of %s", (year, n, first, last) => {
    const months = weeksByMonth(year);
    const weeks = months.flat();
    expect(months).toHaveLength(12);
    expect(weeks).toHaveLength(n);
    expect(weeks[0]?.first).toBe(first);
    expect(weeks.at(-1)?.last).toBe(last);
    for (const m of months) expect([4, 5]).toContain(m.length);
  });

  it("puts a week that spans two months under its Thursday's", () => {
    const months = weeksByMonth("2025");
    expect(months[3]?.[0]?.address).toBe("2025-W14"); // 31 March to 6 April
  });
});

describe("status", () => {
  it.each([
    ["2025", "open"],
    ["2019", "open"],
    ["2018", "closed"],
    ["2026", "upcoming"],
    ["2027", "closed"],
    ["2026-11", "open"],
    ["2026-12", "upcoming"],
    ["2026-W51", "open"],
    ["2026-W52", "upcoming"],
    ["all", "open"],
  ])("%s is %s", (address, want) => {
    const p = parsePeriod(address);
    expect(p && status(p, all)).toBe(want);
  });

  it("closes a kind that isn't offered", () => {
    const p = parsePeriod("2025-W14");
    expect(p && status(p, [offer("year")])).toBe("closed");
  });
});

describe("heard", () => {
  it("says which offered periods have listens", () => {
    const o = offer("year", { heard: ["2025", "2023"] });
    expect(heard("2025", o)).toBe(true);
    expect(heard("2024", o)).toBe(false);
  });
});

describe("nearest", () => {
  const o = offer("year", { heard: ["2025", "2023", "2019"] });
  it.each([
    ["2024", { earlier: "2023", later: "2025" }],
    ["2018", { later: "2019" }],
    ["2030", { earlier: "2025" }],
  ])("to %s are %o", (address, want) => {
    expect(nearest(address, o)).toEqual(want);
  });
});

describe("periodOfDay", () => {
  const upcoming = { address: "2026-W50", availableOn: "2026-12-14" };
  const week = offer("week", { from: "2026-W40", to: "2026-W49", upcoming });
  const month = offer("month", { from: "2026-02", to: "2026-11" });
  const at = (day: string, offers: Offer[]) => periodOfDay(day, offers)?.address ?? null;

  it.each([
    ["2026-12-06", "2026-W49"], // the last week that is over
    ["2026-12-07", "2026-W50"], // the running week: it says when it opens
    ["2026-12-13", "2026-W50"],
    ["2026-12-14", null], // neither open nor running
    ["2026-11-30", "2026-W49"], // in a month that is over, but by its week
    ["2026-09-28", "2026-W40"],
    ["2026-09-27", "2026-09"], // before the weeks the viewer may open: the month
    ["2026-01-31", null], // before both
  ])("is the week of %s: %s", (day, want) => {
    expect(at(day, [week, month])).toBe(want);
  });

  it.each([
    ["2026-11-30", "2026-11"],
    ["2026-12-01", "2026-12"], // the running month
    ["2027-01-01", null],
  ])("is the month of %s without access to weeks: %s", (day, want) => {
    expect(at(day, [month])).toBe(want);
  });

  it("is none without either", () => {
    expect(at("2026-11-30", [offer("year", {}), offer("all-time", {})])).toBeNull();
    expect(at("2026-01-31", [week])).toBeNull();
  });
});

describe("step", () => {
  const go = (address: string, by: -1 | 1, offers = all) => {
    const p = parsePeriod(address);
    return p && step(p, by, offers)?.address;
  };

  it("goes from the first period to the upcoming one, and no further", () => {
    expect(go("2020", -1)).toBe("2019");
    expect(go("2019", -1)).toBeUndefined();
    expect(go("2024", 1)).toBe("2025");
    expect(go("2025", 1)).toBe("2026"); // upcoming
    expect(go("2026", 1)).toBeUndefined();
    expect(go("2026", -1)).toBe("2025");
  });

  it("ends at a year's preview", () => {
    const preview = [offer("year", { to: "2026", preview: true, upcoming: null })];
    expect(go("2026", 1, preview)).toBeUndefined();
    expect(go("2025", 1, preview)).toBe("2026");
  });

  it("crosses New Year by week and by month", () => {
    expect(go("2025-W01", -1)).toBe("2024-W52");
    expect(go("2020-W53", 1)).toBe("2021-W01");
    expect(go("2025-12", 1)).toBe("2026-01");
  });

  it("goes nowhere from all time, nor in a kind that isn't offered", () => {
    expect(go("all", 1)).toBeUndefined();
    expect(go("2025-W14", 1, [offer("year")])).toBeUndefined();
  });

  it("leads back in from a period that isn't open", () => {
    expect(go("2010", 1)).toBe("2019");
    expect(go("2010", -1)).toBeUndefined();
    expect(go("2030", -1)).toBe("2026");
    expect(go("2030", 1)).toBeUndefined();
  });
});

describe("switchKind", () => {
  const to = (address: string, kind: RewindKind, offers = all) => {
    const p = parsePeriod(address);
    const o = offers.find((x) => x.kind === kind);
    return p && o && switchKind(p, o).address;
  };

  it.each([
    ["2025", "month", "2025-12"],
    ["2025-03", "year", "2025"],
    ["2025-W01", "month", "2025-01"], // its Thursday is 2 January 2025
    ["2025-W01", "year", "2025"],
    ["2026-W01", "month", "2026-01"], // 1 January
    ["2026-W01", "year", "2025"], // 2026 isn't open yet
    ["2020-W53", "month", "2020-12"], // 31 December 2020
    ["2020-W53", "year", "2020"],
    ["2025-03", "week", "2025-W13"], // the last Thursday of March is the 27th
    ["2025", "week", "2025-W52"],
    ["2025-W14", "all-time", "all"],
    ["all", "year", "2025"],
    ["all", "month", "2026-11"],
    ["all", "week", "2026-W51"],
  ] as const)("%s to a %s is %s", (address, kind, want) => {
    expect(to(address, kind)).toBe(want);
  });

  it("takes 2026-W53 to December 2026 and to 2026 once they are open", () => {
    const later = [
      offer("year", { to: "2026", preview: false }),
      offer("month", { to: "2026-12" }),
      offer("week", { to: "2026-W53" }),
    ];
    expect(to("2026-W53", "month", later)).toBe("2026-12");
    expect(to("2026-W53", "year", later)).toBe("2026");
  });

  it("goes from a year's preview to its newest month that is over", () => {
    expect(to("2026", "month")).toBe("2026-11");
    expect(to("2026", "week")).toBe("2026-W51");
  });

  it("stays within what the viewer may open", () => {
    expect(to("2019", "month", [offer("month", { from: "2025-11" })])).toBe("2025-11");
    expect(to("2026-12", "year")).toBe("2025");
  });
});

describe("landing", () => {
  it("is the newest available period of the first kind, year first", () => {
    expect(landing(all)).toBe("2025");
    expect(landing([offer("all-time"), offer("week"), offer("month")])).toBe("2026-11");
    expect(landing([offer("all-time"), offer("week")])).toBe("2026-W51");
    expect(landing([offer("all-time")])).toBe("all");
    expect(landing([])).toBeNull();
  });
});

describe("upcomingText", () => {
  it("says when an upcoming period opens", () => {
    const text = (kind: RewindKind, over?: Partial<Offer>) => {
      const u = offer(kind, over).upcoming;
      return u && upcomingText(u);
    };
    expect(text("week")).toBe("This week's Rewind is available on Monday, 28 December.");
    expect(text("month")).toBe("December's Rewind is available on 1 January.");
    expect(text("year")).toBe("Your 2026 Rewind opens on 25 December.");
  });
});
