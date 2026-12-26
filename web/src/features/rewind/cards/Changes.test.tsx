import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import type { Room } from "../Collage";
import { Climbers, columnsFor } from "./Climbers";
import { Comebacks } from "./Comebacks";
import { Discoveries } from "./Discoveries";

const LARGE: Room = { width: 2, height: 2, wide: true, inner: 34.875 };
const TALL: Room = { width: 2, height: 2, wide: false, inner: 20 };
const FLAT: Room = { width: 2, height: 1, wide: true, inner: 34.875 };
const PHONE: Room = { width: 2, height: 1, wide: false, inner: 20 };
const SMALL: Room = { width: 1, height: 1, wide: false, inner: 14 };

const artist = (id: number) => ({ id, name: `Artist ${String(id)}`, cover: null });
const rows = (name: string) =>
  within(screen.getByRole("region", { name })).queryAllByRole("listitem").map(said);

describe("new discoveries", () => {
  const top = [1, 2, 3, 4, 5].map((n) => ({ artist: artist(n), plays: 90 - n }));
  const all: Schemas["RewindDiscoveries"] = {
    artists: 158,
    releases: 1,
    tracks: 1573,
    find: top[0] ?? null,
    top,
  };

  it.each([
    ["large", LARGE, 5],
    ["tall", TALL, 5],
    ["flat", FLAT, 3],
    ["on a phone", PHONE, 1],
    ["small", SMALL, 1],
  ])("%s: the counts and as many artists as fit, the biggest find first", (_, room, n) => {
    render(<Discoveries discoveries={all} room={room} />);
    const terms = screen.getAllByRole("term").map((t) => t.parentElement?.textContent);
    expect(terms).toEqual(["New artists158", "New album1", "New tracks1,573"]);
    const shown = rows("New discoveries");
    expect(shown).toHaveLength(n);
    expect(shown[0]).toBe("Artist 1Biggest find89 plays");
  });

  it("names no find when no new artist had 5 plays", () => {
    render(<Discoveries discoveries={{ ...all, find: null }} room={SMALL} />);
    expect(rows("New discoveries")).toEqual([]);
  });
});

describe("comebacks", () => {
  const back: Schemas["RewindComeback"] = {
    artist: artist(1),
    months: 12,
    last: "2025-05-26",
    back: "2026-W22",
  };

  it.each([
    ["flat", FLAT, "After 12 months · last heard 26 May 2025 · back Week 22, 2026"],
    ["on a phone", PHONE, "After 12 months · back Week 22, 2026"],
    ["small", SMALL, "After 12 months"],
    ["flat, but narrower", { ...FLAT, inner: 26 }, "After 12 months · back Week 22, 2026"],
  ])("%s: how long they were away, with the dates there is room for", (_, room, text) => {
    render(<Comebacks comebacks={[back, { ...back, artist: artist(2) }]} room={room} />);
    expect(rows("Comebacks")).toEqual([`Artist 1${text}`, `Artist 2${text}`]);
  });

  it("without dates a guest may not know", () => {
    render(<Comebacks comebacks={[{ ...back, last: null, back: null }]} room={FLAT} />);
    expect(rows("Comeback")).toEqual(["Artist 1After 12 months"]);
  });
});

describe("climbers and fallers", () => {
  const move = (id: number, was: number, now: number) => ({ artist: artist(id), was, now });
  const climbers: Schemas["RewindClimbers"] = {
    in: [move(1, 3, 1), move(2, 1, 2), move(3, 0, 3), move(4, 23, 4)],
    out: [move(5, 9, 13), move(6, 10, 0)],
  };

  it("says up, down, new and out", () => {
    render(<Climbers climbers={climbers} room={LARGE} />);
    expect(rows("Climbers and fallers")).toEqual([
      "Artist 1Number 1Up 2",
      "Artist 2Number 2Down 1",
      "Artist 3Number 3New",
      "Artist 4Number 4Up 19",
      "Artist 5Was number 9Out",
      "Artist 6Was number 10Out",
    ]);
  });

  it.each([
    [
      "flat",
      FLAT,
      [
        [1, 2, 3],
        [5, 6],
      ],
    ],
    ["tall", TALL, [[1, 2, 3, 4, 5, 6]]],
    ["on a phone", PHONE, [[1, 2, 5]]],
    ["small", SMALL, [[1, 2, 5]]],
  ])("%s: shows as many as fit, some that left among them", (_, room, want) => {
    const ids = columnsFor(climbers, room).map((c) => c.map((m) => m.artist.id));
    expect(ids).toEqual(want);
  });

  it("fills up with the others when only one kind is there", () => {
    const ids = (c: Schemas["RewindClimbers"], room: Room) =>
      columnsFor(c, room).map((l) => l.map((m) => m.artist.id));
    expect(ids({ ...climbers, out: [] }, PHONE)).toEqual([[1, 2, 3]]);
    expect(ids({ ...climbers, out: [] }, FLAT)).toEqual([[1, 2, 3], [4]]);
    expect(ids({ ...climbers, in: [] }, PHONE)).toEqual([[5, 6]]);
    expect(ids({ ...climbers, in: [] }, FLAT)).toEqual([[5, 6]]);
  });
});
