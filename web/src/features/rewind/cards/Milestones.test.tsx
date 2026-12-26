import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import {
  AlbumMilestones,
  ArtistMilestones,
  Bookends,
  Milestones,
  TrackMilestones,
} from "./Milestones";

const artist = { id: 1, name: "Someone", cover: null };
const track: Schemas["RewindTrack"] = {
  id: 1,
  name: "Otherside",
  cover: null,
  artist,
  credit: [],
};
const items = (name: string) =>
  within(screen.getByRole("region", { name })).getAllByRole("listitem").map(said);

describe("your milestones", () => {
  const milestones: Schemas["RewindMilestones"] = {
    plays: [
      { plays: 25000, date: "2024-05-01", track },
      { plays: 50000, date: "2025-05-01", track },
    ],
    minutes: [{ minutes: 100000, date: "2025-W11" }],
  };

  it.each([
    ["flat", { width: 2, height: 1, wide: true, inner: 34.875 }],
    ["on a phone", { width: 2, height: 1, wide: false, inner: 20 }],
    ["small", { width: 1, height: 1, wide: false, inner: 14 }],
  ])("%s: every one, the latest first, reachable by keyboard", (_, room) => {
    render(<Milestones milestones={milestones} room={room} />);
    expect(items("Your milestones")).toEqual([
      "50,000 plays1 May 2025Otherside · Someone",
      "25,000 plays1 May 2024Otherside · Someone",
      "100,000 minutesWeek 11, 2025",
    ]);
    expect(screen.getByRole("group", { name: "Plays and listening time" })).toHaveAttribute(
      "tabindex",
      "0",
    );
  });

  it("without the track and without a date for a guest", () => {
    const guests = { plays: [{ plays: 1000, date: null, track: null }], minutes: [] };
    render(
      <Milestones milestones={guests} room={{ width: 1, height: 1, wide: false, inner: 14 }} />,
    );
    expect(items("Your milestones")).toEqual(["1,000 plays"]);
  });
});

describe("the favourites' milestones", () => {
  it("artists", () => {
    render(<ArtistMilestones reached={[{ artist, plays: 6000, date: "2026-10-18" }]} />);
    expect(items("Artist milestones")).toEqual(["Someone18 Oct 20266,000 plays"]);
  });

  it("albums, with their artist and no date where none may be known", () => {
    const release = { ...artist, name: "Californication", artist, compilation: false };
    render(
      <AlbumMilestones
        reached={[
          { release, plays: 500, date: "2026-10" },
          { release: { ...release, id: 2 }, plays: 50, date: null },
        ]}
      />,
    );
    expect(items("Album milestones")).toEqual([
      "CalifornicationOctober 2026 · Someone500 plays",
      "CalifornicationSomeone50 plays",
    ]);
  });

  it("tracks, with their credit", () => {
    render(<TrackMilestones reached={[{ track, plays: 100, date: "2026-W01" }]} />);
    expect(items("Track milestones")).toEqual(["OthersideWeek 1, 2026 · Someone100 plays"]);
  });
});

describe("bookends", () => {
  const first = { track, at: "2025-01-01T00:05:12" };
  it("are a year's first and last listen with their time", () => {
    render(<Bookends bookends={{ first, last: { track, at: "2025-12-31T23:58:00" } }} />);
    expect(items("Bookends")).toEqual([
      "OthersideFirst: 1 Jan 2025, 00:05 · Someone",
      "OthersideLast: 31 Dec 2025, 23:58 · Someone",
    ]);
  });

  it("are the first alone while there is no last", () => {
    render(<Bookends bookends={{ first, last: null }} />);
    expect(items("First listen")).toHaveLength(1);
  });
});
