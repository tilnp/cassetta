import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import type { Room } from "../Collage";
import { albumsOf, artistsOf, TopCard, tracksOf } from "./TopCard";

const cover = (n: number) => ({ small: `/s${String(n)}`, large: `/l${String(n)}` });
const counts = (n: number) => ({ rank: n, id: n, plays: 100 - n, durationMs: 0, cover: cover(n) });
const ranks = [1, 2, 3, 4, 5];

const artists: Schemas["RewindTopArtists"] = {
  artists: ranks.map((n) => ({ ...counts(n), name: `Artist ${String(n)}` })),
  share: 0.254,
  since: "2023-W11",
};
const albums: Schemas["ReleaseEntry"][] = ranks.map((n) => ({
  ...counts(n),
  name: `Album ${String(n)}`,
  artist: { id: 9, name: "Its artist" },
  compilation: false,
}));
const tracks: Schemas["TrackEntry"][] = ranks.map((n) => ({
  ...counts(n),
  name: `Track ${String(n)}`,
  artist: { id: 9, name: "Its artist" },
  credit:
    n === 1
      ? [
          { id: 9, name: "Its artist" },
          { id: 8, name: "A guest" },
        ]
      : [],
}));

const LARGE: Room = { width: 2, height: 2, wide: true, inner: 34.875 };
const PHONE: Room = { width: 2, height: 2, wide: false, inner: 20 };
const FLAT: Room = { width: 2, height: 1, wide: true, inner: 34.875 };
const SMALL: Room = { width: 1, height: 1, wide: false, inner: 14 };

const images = () => [...document.querySelectorAll("img")].map((i) => i.getAttribute("src"));

describe.each([
  ["wide", LARGE],
  ["on a phone", PHONE],
])("the top artists, two rows tall, %s", (_, room) => {
  it("shows the first over its cover and the other four", () => {
    render(<TopCard {...artistsOf(artists)} room={room} />);
    const card = screen.getByRole("region", { name: "Top artists" });
    const hero = card.querySelector("[data-hero]");
    expect(hero && said(hero)).toBe(
      "1 Artist 199 plays · 25% of all playsWith you since Week 11, 2023",
    );
    const rows = within(card).getAllByRole("listitem");
    expect(rows.map(said)).toEqual([
      "2Artist 298 plays",
      "3Artist 397 plays",
      "4Artist 496 plays",
      "5Artist 595 plays",
    ]);
    expect(images()).toEqual(["/l1", "/s2", "/s3", "/s4", "/s5"]);
  });
});

it("says nothing of since when an artist is known if the viewer may not know", () => {
  render(<TopCard {...artistsOf({ ...artists, since: null })} room={LARGE} />);
  expect(document.querySelector("[data-hero]")).toHaveTextContent(/of all plays$/);
});

it("one row tall, shows the first three with their artists", () => {
  render(<TopCard {...albumsOf(albums)} room={FLAT} />);
  const rows = within(screen.getByRole("region", { name: "Top albums" })).getAllByRole("listitem");
  expect(rows.map(said)).toEqual([
    "1Album 1Its artist99 plays",
    "2Album 2Its artist98 plays",
    "3Album 3Its artist97 plays",
  ]);
});

it("in the smallest size, shows the first alone, a track with its credit", () => {
  render(<TopCard {...tracksOf(tracks)} room={SMALL} />);
  const card = screen.getByRole("region", { name: "Top tracks" });
  expect(said(card)).toBe("Top tracksTrack 1Its artist, A guest99 plays");
  expect(images()).toEqual(["/l1"]);
});

it("shows what there is when there are fewer", () => {
  render(
    <TopCard {...artistsOf({ ...artists, artists: artists.artists.slice(0, 1) })} room={LARGE} />,
  );
  expect(document.querySelector("[data-hero]")).toBeInTheDocument();
  expect(screen.queryAllByRole("listitem")).toHaveLength(0);
});
