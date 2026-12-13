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

describe("formatListeningTime", () => {
  it("shows minutes, hours or days", () => {
    const ms = 123_456 * 60_000;
    expect(formatListeningTime(ms, "minutes")).toEqual({
      short: "123,456 min",
      long: "123,456 minutes",
    });
    expect(formatListeningTime(ms, "hours")).toEqual({ short: "2,058 h", long: "2,058 hours" });
    expect(formatListeningTime(ms, "days")).toEqual({ short: "85.7 days", long: "85.7 days" });
    expect(formatListeningTime(90 * 60_000, "hours")).toEqual({
      short: "1.5 h",
      long: "1.5 hours",
    });
    expect(formatListeningTime(60 * 60_000, "hours")).toEqual({ short: "1 h", long: "1 hour" });
    expect(formatListeningTime(60_000, "minutes")).toEqual({ short: "1 min", long: "1 minute" });
    expect(formatListeningTime(0, "days")).toEqual({ short: "0 days", long: "0 days" });
  });
});

describe("StatsBlock", () => {
  it("shows the all-time totals and days", () => {
    render(<StatsBlock totals={t} streaks={streaks()} />);
    const region = screen.getByRole("region", { name: "All time" });
    expect(
      within(region)
        .getAllByRole("term")
        .map((d) => d.textContent),
    ).toEqual([
      "Plays",
      "Listening time",
      "Artists",
      "Albums",
      "Tracks",
      "Days active",
      "Average daily plays",
      "Longest streak",
      "Current streak",
    ]);
    expect(tile("Plays")).toHaveTextContent("66,162");
    expect(tile("Artists")).toHaveTextContent("4,321");
    expect(tile("Albums")).toHaveTextContent("2,100");
    expect(tile("Tracks")).toHaveTextContent("9,876");
    expect(tile("Days active")).toHaveTextContent("1,204");
    expect(tile("Average daily plays")).toHaveTextContent("37.3");
    expect(tile("Longest streak")).toHaveTextContent("12 days3 Mar 2025 – 14 Mar 2025");
    expect(tile("Current streak")).toHaveTextContent("3 days11 Dec 2026 – 13 Dec 2026");
  });

  it("shows a streak's length alone when the API gives no dates", () => {
    render(
      <StatsBlock
        totals={t}
        streaks={streaks({
          longest: { days: 12, first: null, last: null },
          current: { days: 1, first: null, last: null },
        })}
      />,
    );
    expect(tile("Longest streak")).toHaveTextContent(/^12 days$/);
    expect(tile("Current streak")).toHaveTextContent(/^1 day$/);
    // The dates' line keeps its place, empty, so the tiles are as tall with dates, without, and loading.
    for (const name of ["Longest streak", "Current streak"])
      expect(tile(name).querySelector("[data-streak-dates]")).toBeEmptyDOMElement();
  });

  it("shows a one-day streak with one date, and no current streak as 0 days", () => {
    render(
      <StatsBlock
        totals={t}
        streaks={streaks({
          longest: { days: 1, first: "2025-03-03", last: "2025-03-03" },
          current: { days: 0, first: null, last: null },
        })}
      />,
    );
    expect(tile("Longest streak")).toHaveTextContent(/^1 day3 Mar 2025$/);
    expect(tile("Current streak")).toHaveTextContent(/^0 days$/);
  });

  it("cycles listening time minutes → hours → days → minutes, announcing each, starting in minutes", async () => {
    const { unmount } = render(<StatsBlock totals={t} streaks={streaks()} />);
    const button = screen.getByRole("button", {
      name: "Listening time: 123,456 min (123,456 minutes). Show in hours",
    });
    expect(button).toHaveTextContent("123,456 min");
    const live = screen.getByTestId("listening-time-live");
    expect(live).toHaveAttribute("aria-live", "polite");
    expect(live).toBeEmptyDOMElement();
    await userEvent.click(button);
    expect(button).toHaveAccessibleName("Listening time: 2,058 h (2,058 hours). Show in days");
    expect(live).toHaveTextContent("Listening time: 2,058 hours");
    await userEvent.click(button);
    expect(button).toHaveAccessibleName("Listening time: 85.7 days. Show in minutes");
    expect(live).toHaveTextContent("Listening time: 85.7 days");
    await userEvent.click(button);
    expect(button).toHaveTextContent("123,456 min");
    unmount();
    render(<StatsBlock totals={t} streaks={streaks()} />);
    expect(screen.getByRole("button", { name: /^Listening time/ })).toHaveTextContent(
      "123,456 min",
    );
  });

  it("is the same tiles as skeletons while loading", () => {
    const { container } = render(<StatsBlock />);
    expect(screen.getByRole("region", { name: "All time" })).toBeInTheDocument();
    expect(container.querySelectorAll("[data-skeleton^='stat-']")).toHaveLength(9);
    expect(container.querySelectorAll("[data-streak-dates]")).toHaveLength(2);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
