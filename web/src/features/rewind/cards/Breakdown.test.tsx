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
    render(<Breakdown breakdown={months} />);
    const chart = within(screen.getByRole("region", { name: "Plays by month" })).getByRole(
      "listbox",
      { name: "Plays by month" },
    );
    expect(
      within(chart)
        .getAllByRole("option")
        .map((o) => o.getAttribute("aria-label")),
    ).toEqual([
      "January 2025: 10 plays, Good Life, OneRepublic",
      "February 2025: 0 plays",
      "March 2025: 1,234 plays, Good Life, OneRepublic",
    ]);
    expect(heights()[1]).toBe("0%");
    expect(heights()[2]).toBe("100%");
  });

  it("says the busiest one until another is pointed at or tapped", async () => {
    render(<Breakdown breakdown={months} />);
    expect(readout()).toBe("March 2025 · 1,234 plays · Good Life, OneRepublic");
    const [january, february] = screen.getAllByRole("option") as [HTMLElement, HTMLElement];
    await userEvent.hover(january);
    expect(readout()).toBe("January 2025 · 10 plays · Good Life, OneRepublic");
    await userEvent.unhover(screen.getByRole("listbox"));
    expect(readout()).toMatch(/^March/);
    await userEvent.pointer({ keys: "[TouchA]", target: february });
    expect(readout()).toBe("February 2025 · 0 plays");
  });

  it("is one tab stop whose arrows move from bar to bar", async () => {
    render(<Breakdown breakdown={months} />);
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
      <Breakdown breakdown={{ by: "day", bars: [10, 11, 12].map((n) => day("2025-03", n)) }} />,
    );
    expect(ticks()).toEqual(["Mon", "Tue", "Wed"]);
    expect(readout()).toBe("Wed, 12 Mar 2025 · 12 plays");
    unmount();
    const bars = Array.from({ length: 31 }, (_, i) => day("2025-03", i + 1));
    render(<Breakdown breakdown={{ by: "day", bars }} />);
    expect(ticks()).toEqual(["1", "8", "15", "22", "29"]);
  });

  it("names at most eight of many years", () => {
    const bars = Array.from({ length: 21 }, (_, i) => bar(String(2005 + i), i + 1));
    render(<Breakdown breakdown={{ by: "year", bars }} />);
    // A label inside an option would have to be in its name too (axe: label-content-name-mismatch).
    for (const option of screen.getAllByRole("option")) expect(option.textContent).toBe("");
    expect(ticks().length).toBeLessThanOrEqual(8);
    expect(ticks()[0]).toBe("2005");
  });
});
