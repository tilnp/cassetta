import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import type { Schemas } from "../../../api/client";
import { rewind } from "../../../test/handlers";
import { formatChange, MainCard } from "./MainCard";

const { main } = rewind();
const change: Schemas["RewindChange"] = {
  with: "2024",
  sameDays: false,
  plays: 12,
  durationMs: -3,
  daysActive: 0,
  artists: null,
  releases: 1250,
  tracks: 4,
};

function values(): Record<string, string> {
  return Object.fromEntries(
    screen
      .getAllByRole("term")
      .map((t) => [t.textContent, t.parentElement?.querySelector("dd")?.textContent ?? ""]),
  );
}

it("formats a change", () => {
  expect([12, -3, 0, 1250].map(formatChange)).toEqual(["+12%", "−3%", "0%", "+1,250%"]);
});

describe("the main card", () => {
  it("has every number, without changes when there is nothing to compare with", () => {
    render(<MainCard main={main} />);
    expect(values()).toMatchObject({
      Plays: "1,234",
      "Days active": "210",
      Artists: "87",
      Albums: "120",
      Tracks: "456",
    });
    expect(document.querySelectorAll("[data-change]")).toHaveLength(0);
    expect(screen.queryByText(/^Compared with/)).toBeNull();
  });

  it("says one of each in the singular", () => {
    render(
      <MainCard main={{ ...main, plays: 1, daysActive: 1, artists: 1, releases: 1, tracks: 1 }} />,
    );
    expect(Object.keys(values())).toEqual([
      "Play",
      "Listening time",
      "Day active",
      "Artist",
      "Album",
      "Track",
    ]);
  });

  it("shows the listening time in minutes, then hours, days and minutes again", async () => {
    render(<MainCard main={main} />);
    const time = screen.getByRole("button", { name: /^Listening time/ });
    expect(time).toHaveTextContent("4,000 minutes");
    await userEvent.click(time);
    expect(time).toHaveTextContent("66.7 hours");
    await userEvent.click(time);
    expect(time).toHaveTextContent("2.8 days");
    await userEvent.click(time);
    expect(time).toHaveTextContent("4,000 minutes");
  });

  it("shows each number's change and what it is compared with, and none for one that was 0", () => {
    render(<MainCard main={{ ...main, change }} />);
    const shown = [...document.querySelectorAll<HTMLElement>("[data-change]")].map((e) => [
      e.dataset["change"],
      e.textContent,
    ]);
    expect(shown).toEqual([
      ["plays", "+12%"],
      ["durationMs", "−3%"],
      ["daysActive", "0%"],
      ["releases", "+1,250%"],
      ["tracks", "+4%"],
    ]);
    expect(screen.getByText("Compared with 2024")).toBeVisible();
  });

  it("says that a preview is compared with the same days", () => {
    render(<MainCard main={{ ...main, change: { ...change, sameDays: true, with: "2025" } }} />);
    expect(screen.getByText("Compared with the same days of 2025")).toBeVisible();
  });
});
