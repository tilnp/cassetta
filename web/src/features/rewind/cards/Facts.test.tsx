import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import { Binge, OnRepeat, Session } from "./Facts";
import { TopDays } from "./TopDays";

const text = (name: string) =>
  [...screen.getByRole("region", { name }).querySelectorAll("p")].map(said);

const track: Schemas["RewindTrack"] = {
  id: 1,
  name: "Good Life",
  cover: { small: "/s", large: "/l" },
  artist: { id: 2, name: "OneRepublic" },
  credit: [],
};

describe("on repeat", () => {
  it("names the track, its plays and the week", () => {
    render(<OnRepeat onRepeat={{ track, plays: 63, week: "2026-W22" }} />);
    expect(text("On repeat")).toEqual([
      "63 plays",
      "Good Life",
      "OneRepublic",
      "In one week: Week 22, 2026",
    ]);
    expect(document.querySelector("img")).toHaveAttribute("src", "/l");
  });

  it("says no week a guest may not know", () => {
    render(<OnRepeat onRepeat={{ track, plays: 63, week: null }} />);
    expect(text("On repeat").at(-1)).toBe("In one week");
  });
});

describe("the longest session", () => {
  it("says how long it was, its plays and its day", () => {
    render(<Session session={{ seconds: 5100, plays: 21, date: "2026-01-09" }} />);
    expect(text("Longest session")).toEqual([
      "1 h 25 min",
      "21 plays without a break",
      "9 Jan 2026",
    ]);
  });

  it("without its day for a guest", () => {
    render(<Session session={{ seconds: 5100, plays: 21, date: null }} />);
    expect(text("Longest session")).toHaveLength(2);
  });
});

describe("the biggest binge", () => {
  const artist = { id: 1, name: "Pashanim", cover: null };
  it("says how many in a row, whose and when", () => {
    render(<Binge binge={{ artist, plays: 47, date: "2026-06-09" }} />);
    expect(text("Biggest binge")).toEqual(["47 plays", "Pashanim", "In a row: 9 Jun 2026"]);
  });

  it("without its day for a guest", () => {
    render(<Binge binge={{ artist, plays: 47, date: null }} />);
    expect(text("Biggest binge")).toEqual(["47 plays", "Pashanim", "In a row"]);
  });
});

describe("the top days", () => {
  const topDays: Schemas["RewindTopDays"] = {
    days: [
      { date: "2026-12-25", plays: 153, durationMs: 0 },
      { date: "2026-05-01", plays: 1, durationMs: 0 },
    ],
    streak: { days: 46, first: "2026-09-29", last: "2026-11-13" },
  };
  const card = () => screen.getByRole("region", { name: "Top days" });

  it.each([
    ["flat", { width: 2, height: 1, wide: true, inner: 34.875 }],
    ["on a phone", { width: 2, height: 1, wide: false, inner: 20 }],
    ["small", { width: 1, height: 1, wide: false, inner: 14 }],
  ])("%s: the days and the longest streak", (_, room) => {
    render(<TopDays topDays={topDays} room={room} />);
    expect(within(card()).getAllByRole("listitem").map(said)).toEqual([
      "Fri, 25 Dec 2026153 plays",
      "Fri, 1 May 20261 play",
    ]);
    expect(card()).toHaveTextContent("46 days");
    expect(card()).toHaveTextContent("Longest streak");
    if (room.wide) expect(card()).toHaveTextContent("29 Sep 2026 – 13 Nov 2026");
  });
});
