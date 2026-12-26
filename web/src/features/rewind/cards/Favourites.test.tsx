import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import { Diversity, Duo } from "./Facts";
import { DeepDives, Loyal } from "./Favourites";

const artist = (id: number) => ({ id, name: `Artist ${String(id)}`, cover: null });
const items = (name: string) =>
  within(screen.getByRole("region", { name })).getAllByRole("listitem").map(said);
const text = (name: string) =>
  [...screen.getByRole("region", { name }).querySelectorAll("p")].map(said);

it("deep dives: three albums with how many of their tracks were played, never completed", () => {
  const deepDives: Schemas["RewindDeepDive"][] = [13, 10, 8, 5].map((tracks, i) => ({
    release: { ...artist(i), name: `Album ${String(i)}`, artist: artist(9), compilation: false },
    tracks,
  }));
  render(<DeepDives deepDives={deepDives} />);
  expect(items("Deep dives")).toEqual([
    "Album 013 tracks played · Artist 9",
    "Album 110 tracks played · Artist 9",
    "Album 28 tracks played · Artist 9",
  ]);
  expect(document.body.textContent).not.toMatch(/complete/i);
});

describe("loyal favourites", () => {
  const loyal = { artists: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map(artist), count: 12, parts: 11 };

  it.each([
    ["flat", { width: 2, height: 1, wide: true, inner: 34.875 }, 7],
    ["on a phone", { width: 2, height: 1, wide: false, inner: 20 }, 4],
    ["small", { width: 1, height: 1, wide: false, inner: 14 }, 3],
  ])("%s: as many artists as fit, and how many there are", (_, room, n) => {
    render(<Loyal loyal={loyal} per="month" room={room} />);
    expect(text("Loyal favourites")).toEqual(["12 artists in the top 10 of all 11 months"]);
    expect(items("Loyal favourites")).toEqual(
      Array.from({ length: n }, (_, i) => `Artist ${String(i + 1)}`),
    );
  });

  it.each([
    [26, 5], // side by side, but not wide enough for seven
    [11, 2], // the smallest card at 1024 px
    [8, 1],
  ])("in %s rem shows %s covers, so none is over another", (inner, n) => {
    const room = { width: 1, height: 1, wide: inner > 25, inner };
    render(<Loyal loyal={loyal} per="month" room={room} />);
    expect(items("Loyal favourites")).toHaveLength(n);
  });

  it("counts years for all time", () => {
    const room = { width: 1, height: 1, wide: false, inner: 14 };
    render(<Loyal loyal={{ artists: [artist(1)], count: 1, parts: 4 }} per="year" room={room} />);
    expect(text("Loyal favourites")).toEqual(["1 artist in the top 10 of all 4 years"]);
  });
});

it("best duo: both artists and their plays together", () => {
  render(<Duo duo={{ artists: [artist(1), artist(2)], plays: 1078 }} />);
  expect(text("Best duo")).toEqual(["1,078 plays", "Artist 1 & Artist 2", "Played together"]);
});

describe("diversity", () => {
  it("says the top artists' part and how many were played once", () => {
    render(<Diversity diversity={{ share: 0.654, top: 10, playedOnce: 8 }} />);
    expect(text("Diversity")).toEqual([
      "65%",
      "of plays by the top 10 artists",
      "8 artists played only once",
    ]);
  });

  it("with one artist", () => {
    render(<Diversity diversity={{ share: 1, top: 1, playedOnce: 1 }} />);
    expect(text("Diversity")).toEqual([
      "100%",
      "of plays by one artist",
      "1 artist played only once",
    ]);
  });
});
