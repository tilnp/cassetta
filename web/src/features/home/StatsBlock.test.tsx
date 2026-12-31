import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import type { Schemas } from "../../api/client";
import { totals } from "../../test/handlers";
import { frames, setMotion } from "../../test/motion";
import { formatListeningTime, StatsBlock } from "./StatsBlock";

function streaks(over: Partial<Schemas["Streaks"]> = {}): Schemas["Streaks"] {
  return {
    timeframe: { kind: "all-time", first: null, last: null },
    longest: { days: 12, first: "2025-03-03", last: "2025-03-14" },
    current: { days: 3, first: "2026-12-11", last: "2026-12-13" },
    activeDays: 1204,
    averageDailyPlays: 37.2849,
    ...over,
  };
}

const t = totals({
  plays: 50240,
  durationMs: (123_456 * 60 + 30) * 1000,
  artists: 4321,
  releases: 2100,
  tracks: 9876,
});

function tile(label: string) {
  const term = screen.getByText(label, { selector: "dt" });
  return term.nextElementSibling as HTMLElement;
}

function dates() {
  return document.querySelector("[data-streak-dates]");
}

describe("formatListeningTime", () => {
  it("shows minutes, hours or days", () => {
    const ms = 123_456 * 60_000;
    expect(formatListeningTime(ms, "minutes")).toEqual({ figure: "123,456", unit: "minutes" });
    expect(formatListeningTime(ms, "hours")).toEqual({ figure: "2,058", unit: "hours" });
    expect(formatListeningTime(ms, "days")).toEqual({ figure: "85.7", unit: "days" });
    expect(formatListeningTime(90 * 60_000, "hours")).toEqual({ figure: "1.5", unit: "hours" });
    expect(formatListeningTime(60 * 60_000, "hours")).toEqual({ figure: "1", unit: "hour" });
    expect(formatListeningTime(60_000, "minutes")).toEqual({ figure: "1", unit: "minute" });
    expect(formatListeningTime(0, "days")).toEqual({ figure: "0", unit: "days" });
  });
});

// docs/design.md (Home): inline stats, the figure then its label, in the order minutes, plays, tracks, average daily
// plays, albums, days active, artists, longest streak (dates under it), so the longest streak is the last tile; one
// list, on a phone too (owner, 2026-12-15, review 7, the final review and review 8).
describe("StatsBlock", () => {
  it("shows the all-time stats in one list, in order, the figure before its label", () => {
    render(<StatsBlock totals={t} streaks={streaks()} />);
    const region = screen.getByRole("region", { name: "All time" });
    const lists = region.querySelectorAll("dl");
    expect(lists).toHaveLength(1);
    expect(
      within(lists[0] as HTMLElement)
        .getAllByRole("term")
        .map((d) => d.textContent),
    ).toEqual([
      "Listening time",
      "Plays",
      "Tracks",
      "Average daily plays",
      "Albums",
      "Days active",
      "Artists",
      "Longest streak",
    ]);
    // The list is the grid, at every width.
    expect(lists[0]).toHaveAttribute("data-stats-layout");
    expect(tile("Plays")).toHaveTextContent(/^50,240$/);
    expect(tile("Tracks")).toHaveTextContent(/^9,876$/);
    expect(tile("Albums")).toHaveTextContent(/^2,100$/);
    expect(tile("Artists")).toHaveTextContent(/^4,321$/);
    expect(tile("Days active")).toHaveTextContent(/^1,204$/);
    expect(tile("Longest streak")).toHaveTextContent(/^12 days$/);
    expect(tile("Average daily plays")).toHaveTextContent(/^37.3$/);
    expect(dates()).toHaveTextContent(/^3 Mar 2025 – 14 Mar 2025$/);
    // The figure shows before its label (the label is first in the DOM, so a screen reader hears "Plays 50,240").
    expect(tile("Plays")).toHaveClass("order-first");
    expect(region).not.toHaveTextContent("Current streak");
  });

  // docs/design.md (Home): one grid, the tiles in order. Beside the heatmap 2 columns × 4 rows, row by row; without
  // it, on a desktop, filled column by column (owner, 2026-12-15, review 8): 4 × 2 when the block is wide enough,
  // the heatmap-on layout's pairs in its columns, else 3 × 3 with the first cell of the third column empty, so the
  // longest streak is the bottom-right tile. Rows are as tall as their own tiles (auto). Phones: 2 columns × 4 rows,
  // row by row. The geometry is checked in e2e (home.spec.ts); here the layout each case asks for.
  it("is 2 columns × 4 rows, row by row, on a desktop beside the heatmap", () => {
    render(<StatsBlock totals={t} streaks={streaks()} heatmap />);
    const grid = document.querySelector("[data-stats-layout]");
    expect(grid).toHaveAttribute("data-stats-layout", "beside-heatmap");
    expect(grid).toHaveClass("grid-cols-2", "md:grid-cols-2");
    expect(grid?.className).not.toMatch(/grid-flow-col|grid-rows/);
    expect(tile("Artists").parentElement?.className).not.toMatch(/row-start/);
  });

  it("fills by columns on a desktop without the heatmap: 4 × 2 when it fits, else 3 × 3", () => {
    render(<StatsBlock totals={t} streaks={streaks()} heatmap={false} />);
    const grid = document.querySelector("[data-stats-layout]");
    expect(grid).toHaveAttribute("data-stats-layout", "row");
    expect(grid).toHaveClass(
      "grid-cols-2",
      "md:grid-flow-col",
      "md:@max-4xl:grid-cols-3",
      "md:@max-4xl:grid-rows-[repeat(3,auto)]",
      "@4xl:grid-cols-4",
      "@4xl:grid-rows-[repeat(2,auto)]",
    );
    expect(grid?.closest("section")).toHaveClass("@container");
    // Three columns: artists starts the third column's second row, so the longest streak after it is bottom right.
    expect(tile("Artists").parentElement).toHaveClass("md:@max-4xl:row-start-2");
    for (const other of ["Albums", "Average daily plays", "Longest streak"])
      expect(tile(other).parentElement?.className).not.toMatch(/row-start|col-start/);
  });

  it("keeps the layout it is given while loading", () => {
    render(<StatsBlock heatmap={false} />);
    expect(document.querySelector("[data-stats-layout]")).toHaveAttribute(
      "data-stats-layout",
      "row",
    );
  });

  it("shows a streak's length alone when the API gives no dates, the line keeping its place", () => {
    render(
      <StatsBlock
        totals={t}
        streaks={streaks({ longest: { days: 12, first: null, last: null } })}
      />,
    );
    expect(tile("Longest streak")).toHaveTextContent(/^12 days$/);
    expect(dates()).toBeEmptyDOMElement();
  });

  it("shows a one-day streak with one date", () => {
    render(
      <StatsBlock
        totals={t}
        streaks={streaks({ longest: { days: 1, first: "2025-03-03", last: "2025-03-03" } })}
      />,
    );
    expect(tile("Longest streak")).toHaveTextContent(/^1 day$/);
    expect(dates()).toHaveTextContent(/^3 Mar 2025$/);
  });

  it("cycles listening time minutes → hours → days → minutes, announcing each, starting in minutes", async () => {
    const { unmount } = render(<StatsBlock totals={t} streaks={streaks()} />);
    const button = screen.getByRole("button", {
      name: "Listening time: 123,456 minutes. Show in hours",
    });
    expect(button).toHaveTextContent(/^Listening time: 123,456 minutes. Show in hours$/);
    expect(button.querySelector("[data-unit]")).toHaveTextContent(/^minutes$/);
    const live = screen.getByTestId("listening-time-live");
    expect(live).toHaveAttribute("aria-live", "polite");
    expect(live).toBeEmptyDOMElement();
    await userEvent.click(button);
    expect(button).toHaveAccessibleName("Listening time: 2,058 hours. Show in days");
    expect(live).toHaveTextContent("Listening time: 2,058 hours");
    await userEvent.click(button);
    expect(button).toHaveAccessibleName("Listening time: 85.7 days. Show in minutes");
    expect(live).toHaveTextContent("Listening time: 85.7 days");
    await userEvent.click(button);
    expect(button).toHaveAccessibleName("Listening time: 123,456 minutes. Show in hours");
    unmount();
    render(<StatsBlock totals={t} streaks={streaks()} />);
    expect(screen.getByRole("button", { name: /^Listening time/ })).toHaveAccessibleName(
      "Listening time: 123,456 minutes. Show in hours",
    );
  });

  // docs/design.md (Home, All-time stats): the listening time's figure is accent, not underlined, and it stays a real
  // button (its name above, the pointer cursor; the focus ring is the global :focus-visible one).
  it("shows the listening time's figure in accent, a button with the pointer cursor", () => {
    render(<StatsBlock totals={t} streaks={streaks()} />);
    const button = screen.getByRole("button", { name: /^Listening time/ });
    expect(button).toHaveClass("cursor-pointer");
    const figure = button.querySelector("[data-figure]");
    expect(figure).toHaveTextContent(/^123,456$/);
    expect(figure).toHaveClass("text-accent");
    expect(figure?.className).not.toMatch(/underline|decoration/);
  });

  it("is the same grid with a block for each figure while loading", () => {
    const { container } = render(<StatsBlock />);
    const region = screen.getByRole("region", { name: "All time" });
    expect(region.querySelectorAll("dl")).toHaveLength(1);
    expect(container.querySelectorAll("[data-skeleton^='stat-']")).toHaveLength(8);
    expect(container.querySelectorAll("[data-streak-dates]")).toHaveLength(1);
    expect(screen.queryByRole("button")).toBeNull();
    expect(
      within(region)
        .getAllByRole("term")
        .map((d) => d.textContent),
    ).toContain("Plays");
  });
});

// docs/design.md (Motion): the eight numbers count up together when the stats appear, and never again.
describe("the numbers counting up", () => {
  const counting = () =>
    [...document.querySelectorAll("[data-counting]")].map((e) => e.firstChild?.textContent);

  it("is all eight, once", () => {
    setMotion({ count: "900ms" });
    const { run } = frames();
    const { rerender } = render(<StatsBlock />);
    expect(counting()).toEqual([]); // the skeleton has none
    rerender(<StatsBlock totals={t} streaks={streaks()} />);
    expect(counting()).toEqual([
      "123,456",
      "50,240",
      "9,876",
      "37.3",
      "2,100",
      "1,204",
      "4,321",
      "12",
    ]);
    expect(tile("Longest streak")).toHaveTextContent(/^12 days$/);
    run(0);
    run(900);
    expect(counting()).toEqual([]);
    rerender(<StatsBlock totals={{ ...t }} streaks={streaks()} />); // read again: the same,
    rerender(<StatsBlock totals={{ ...t, plays: 50241 }} streaks={streaks()} />); // and with one more
    expect(counting()).toEqual([]);
    expect(tile("Plays")).toHaveTextContent(/^50,241$/);
  });

  it("ends for one that changes meanwhile", () => {
    setMotion({ count: "900ms" });
    const { run } = frames();
    const { rerender } = render(<StatsBlock totals={t} streaks={streaks()} />);
    run(0);
    run(300);
    rerender(<StatsBlock totals={{ ...t, plays: 50241 }} streaks={streaks()} />);
    expect(counting()).toHaveLength(7);
    expect(tile("Plays").innerHTML).toMatch(/>50,241<\/span>$/);
  });

  it("leaves the listening time a button: a press shows the next unit at once", async () => {
    setMotion({ count: "900ms" });
    const { run } = frames();
    render(<StatsBlock totals={t} streaks={streaks()} />);
    run(0);
    run(300);
    const time = screen.getByRole("button", {
      name: "Listening time: 123,456 minutes. Show in hours",
    });
    await userEvent.click(time);
    expect(time).toHaveAccessibleName("Listening time: 2,058 hours. Show in days");
    expect(counting()).toHaveLength(7);
    await userEvent.click(time);
    await userEvent.click(time);
    expect(time).toHaveAccessibleName("Listening time: 123,456 minutes. Show in hours");
    expect(counting()).toHaveLength(7);
  });
});
