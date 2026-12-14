import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import type { Schemas } from "../../api/client";
import { totals } from "../../test/handlers";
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
  plays: 66162,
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

// docs/design.md (Home): inline stats, the figure then its label, in the order minutes, plays, tracks, albums,
// artists, days active, average daily plays, longest streak (dates under it), so the longest streak is the last
// tile; on a phone two columns, the first five on the left.
describe("StatsBlock", () => {
  it("shows the all-time stats in two columns, the figure before its label", () => {
    render(<StatsBlock totals={t} streaks={streaks()} />);
    const region = screen.getByRole("region", { name: "All time" });
    const columns = [...region.querySelectorAll("dl")].map((dl) =>
      within(dl)
        .getAllByRole("term")
        .map((d) => d.textContent),
    );
    expect(columns).toEqual([
      ["Listening time", "Plays", "Tracks", "Albums", "Artists"],
      ["Days active", "Average daily plays", "Longest streak"],
    ]);
    expect(tile("Plays")).toHaveTextContent(/^66,162$/);
    expect(tile("Tracks")).toHaveTextContent(/^9,876$/);
    expect(tile("Albums")).toHaveTextContent(/^2,100$/);
    expect(tile("Artists")).toHaveTextContent(/^4,321$/);
    expect(tile("Days active")).toHaveTextContent(/^1,204$/);
    expect(tile("Longest streak")).toHaveTextContent(/^12 days$/);
    expect(tile("Average daily plays")).toHaveTextContent(/^37.3$/);
    expect(dates()).toHaveTextContent(/^3 Mar 2025 – 14 Mar 2025$/);
    // The figure shows before its label (the label is first in the DOM, so a screen reader hears "Plays 66,162").
    expect(tile("Plays")).toHaveClass("order-first");
    expect(region).not.toHaveTextContent("Current streak");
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

  it("is the same columns with a block for each figure while loading", () => {
    const { container } = render(<StatsBlock />);
    const region = screen.getByRole("region", { name: "All time" });
    expect(region.querySelectorAll("dl")).toHaveLength(2);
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
