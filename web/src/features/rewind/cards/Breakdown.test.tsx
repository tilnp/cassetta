import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import type { Schemas } from "../../../api/client";
import { ticks } from "../../../test/text";
import { Breakdown } from "./Breakdown";

const track: Schemas["RewindTrack"] = {
  id: 1,
  name: "Good Life",
  cover: null,
  artist: { id: 2, name: "OneRepublic" },
  credit: [],
};

const bar = (of: string, plays: number, named = false): Schemas["RewindBar"] => ({
  of,
  plays,
  durationMs: 0,
  track: named ? track : null,
});

const months: Schemas["RewindBreakdown"] = {
  by: "month",
  bars: [bar("2025-01", 10, true), bar("2025-02", 0), bar("2025-03", 1234, true)],
};

const readout = () => document.querySelector("[data-readout]")?.textContent;
const heights = () =>
  [...document.querySelectorAll<HTMLElement>("[data-bar]")].map((b) => b.style.height);

describe("the breakdown", () => {
  it("names every month with its plays and its track", () => {
    render(<Breakdown breakdown={months} today="2025-06-01" />);
    const chart = within(screen.getByRole("region", { name: "Plays by month" })).getByRole(
      "listbox",
      { name: "Plays by month" },
    );
    expect(
      within(chart)
        .getAllByRole("option")
        .map((o) => o.getAttribute("aria-label")),
    ).toEqual([
      "January 2025: 10 plays, Good Life by OneRepublic",
      "February 2025: 0 plays",
      "March 2025: 1,234 plays, Good Life by OneRepublic",
    ]);
    expect(heights()[1]).toBe("0%");
    expect(heights()[2]).toBe("100%");
  });

  it("says the busiest one until another is pointed at or tapped", async () => {
    render(<Breakdown breakdown={months} today="2025-06-01" />);
    expect(readout()).toBe("March 2025 · 1,234 plays · Good Life · OneRepublic");
    const [january, february] = screen.getAllByRole("option") as [HTMLElement, HTMLElement];
    await userEvent.hover(january);
    expect(readout()).toBe("January 2025 · 10 plays · Good Life · OneRepublic");
    await userEvent.unhover(screen.getByRole("listbox"));
    expect(readout()).toMatch(/^March/);
    await userEvent.pointer({ keys: "[TouchA]", target: february });
    expect(readout()).toBe("February 2025 · 0 plays");
  });

  it("keeps the focus on the chart when a bar is clicked, so the arrows go on from it", async () => {
    render(<Breakdown breakdown={months} today="2025-06-01" />);
    const chart = screen.getByRole("listbox");
    await userEvent.click(screen.getByRole("option", { name: /^January/ }));
    expect(chart).toHaveFocus();
    await userEvent.keyboard("{ArrowRight}");
    expect(readout()).toMatch(/^February/);
    expect(chart).toHaveFocus();
  });

  it("is one tab stop whose arrows move from bar to bar", async () => {
    render(<Breakdown breakdown={months} today="2025-06-01" />);
    await userEvent.tab();
    const chart = screen.getByRole("listbox");
    expect(chart).toHaveFocus();
    const active = () =>
      document
        .getElementById(chart.getAttribute("aria-activedescendant") ?? "")
        ?.getAttribute("aria-label");
    expect(active()).toMatch(/^March/);
    await userEvent.keyboard("{ArrowLeft}");
    expect(active()).toMatch(/^February/);
    expect(readout()).toMatch(/^February/);
    await userEvent.keyboard("{Home}{ArrowLeft}");
    expect(active()).toMatch(/^January/);
    await userEvent.keyboard("{End}{ArrowRight}");
    expect(active()).toMatch(/^March/);
    await userEvent.tab();
    expect(chart).not.toHaveFocus();
  });

  it("names a week's days and every seventh of a month's", () => {
    const day = (month: string, n: number) => bar(`${month}-${String(n).padStart(2, "0")}`, n);
    const { unmount } = render(
      <Breakdown
        breakdown={{ by: "day", bars: [10, 11, 12].map((n) => day("2025-03", n)) }}
        today="2025-06-01"
      />,
    );
    expect(ticks()).toEqual(["Mon", "Tue", "Wed"]);
    expect(readout()).toBe("Wed, 12 Mar 2025 · 12 plays");
    unmount();
    const bars = Array.from({ length: 31 }, (_, i) => day("2025-03", i + 1));
    render(<Breakdown breakdown={{ by: "day", bars }} today="2025-06-01" />);
    expect(ticks()).toEqual(["1", "8", "15", "22", "29"]);
  });

  // Of 12 years each has 21 px on the narrowest phone, a name 25 (rewind.spec.ts).
  it.each([12, 21])("names at most eight of %s years", (n) => {
    const bars = Array.from({ length: n }, (_, i) => bar(String(2005 + i), i + 1));
    render(<Breakdown breakdown={{ by: "year", bars }} today="2026-01-01" />);
    // A label inside an option would have to be in its name too (axe: label-content-name-mismatch).
    for (const option of screen.getAllByRole("option")) expect(option.textContent).toBe("");
    expect(ticks().length).toBeLessThanOrEqual(8);
    expect(ticks()[0]).toBe("2005");
  });

  // Decided by the owner, 2026-12-26: a year's preview keeps its December, all time its running year, marked.
  it.each([
    ["month", ["2025-10", "2025-11", "2025-12"], "2025-12-26", "December 2025"],
    ["month", ["2025-11", "2025-12"], "2025-12-31", "December 2025"],
    ["year", ["2023", "2024", "2025"], "2025-06-30", "2025"],
  ] as const)("marks the %s that isn't over: %s on %s", (by, parts, today, name) => {
    render(
      <Breakdown breakdown={{ by, bars: parts.map((of, i) => bar(of, i + 1)) }} today={today} />,
    );
    const n = parts.length;
    const options = screen.getAllByRole("option").map((o) => o.getAttribute("aria-label"));
    expect(options.filter((o) => o?.includes("so far"))).toEqual([
      `${name} so far: ${String(n)} plays`,
    ]);
    expect(readout()).toBe(`${name} so far · ${String(n)} plays`);
    expect(ticks().at(-1)).toMatch(/so far$/); // seen without pointing at the bar
    expect(ticks().filter((t) => t.includes("so far"))).toHaveLength(1);
  });

  it.each([["2026-01-01"], [null]])(
    "marks none when every part is over, or today is not known: %s",
    (today) => {
      render(<Breakdown breakdown={{ by: "month", bars: [bar("2025-12", 1)] }} today={today} />);
      expect(document.body.textContent).not.toContain("so far");
    },
  );

  it("marks a running year that has no label of its own", () => {
    const bars = Array.from({ length: 21 }, (_, i) => bar(String(2005 + i), i + 1));
    render(<Breakdown breakdown={{ by: "year", bars }} today="2025-06-30" />);
    expect(ticks().at(-1)).toBe("so far");
  });
});
