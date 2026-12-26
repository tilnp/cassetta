import { describe, expect, it } from "vitest";

import { CARDS, pack, type CardId, type Columns, type Tile } from "./pack";

// place lays tiles out as CSS Grid does with `dense`: each at the first place it fits, rows first.
function place(tiles: Tile[], columns: number): { cells: (CardId | undefined)[][]; rows: number } {
  const cells: (CardId | undefined)[][] = [];
  const free = (r: number, c: number) => cells[r]?.[c] === undefined;
  for (const { id, width, height } of tiles) {
    search: for (let r = 0; ; r++) {
      for (let c = 0; c + width <= columns; c++) {
        const spots = Array.from({ length: width * height }, (_, i): [number, number] => [
          r + Math.floor(i / width),
          c + (i % width),
        ]);
        if (!spots.every(([y, x]) => free(y, x))) continue;
        for (const [y, x] of spots) (cells[y] ??= [])[x] = id;
        break search;
      }
    }
  }
  return { cells, rows: cells.length };
}

function holes(tiles: Tile[], columns: number): number {
  const { cells, rows } = place(tiles, columns);
  const area = tiles.reduce((n, t) => n + t.width * t.height, 0);
  expect(cells.flat().filter((c) => c !== undefined)).toHaveLength(area); // nothing overlaps
  return rows * columns - area;
}

// random is a repeatable source of numbers in [0, 1) (mulberry32).
function random(seed: number): () => number {
  let a = seed;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const COLUMNS: Columns[] = [4, 2, 1];

describe("pack", () => {
  it("puts the main card first, top left, however the cards are given", () => {
    for (const columns of COLUMNS) {
      const tiles = pack([...CARDS].reverse(), columns);
      expect(tiles[0]?.id).toBe("main");
      expect(place(tiles, columns).cells[0]?.[0]).toBe("main");
    }
  });

  it("leaves no hole and no card out, for every random set of cards", () => {
    const next = random(1);
    for (let n = 0; n < 2000; n++) {
      const keep = next();
      const ids = CARDS.filter((id) => id === "main" || next() < keep);
      for (const columns of COLUMNS) {
        const tiles = pack(ids, columns);
        expect(tiles.map((t) => t.id).sort()).toEqual([...ids].sort());
        const left = holes(tiles, columns);
        if (left !== 0)
          throw new Error(`${String(left)} holes in ${String(columns)}: ${ids.join()}`);
      }
    }
  });

  it("gives the same layout for the same cards, in whatever order they come", () => {
    const ids = CARDS.filter((_, i) => i % 3 !== 1 || i === 0);
    for (const columns of COLUMNS)
      expect(pack([...ids].reverse(), columns)).toEqual(pack(ids, columns));
  });

  it("gives every card a size it has, with a year's usual cards", () => {
    const tiles = pack(CARDS, 4);
    const size = (id: CardId) => {
      const t = tiles.find((x) => x.id === id);
      return t && [t.width, t.height];
    };
    expect(size("main")).toEqual([2, 2]);
    expect(size("topArtists")).toEqual([2, 2]);
    expect(size("coverWall")).toEqual([2, 2]);
    expect(tiles.slice(0, 5).map((t) => t.id)).toEqual([
      "main",
      "topArtists",
      "coverWall",
      "topTracks",
      "topReleases",
    ]);
  });

  it("on a phone gives lists and charts both columns and the main card the whole width", () => {
    const tiles = pack(CARDS, 2);
    const narrow = tiles.filter((t) => t.width === 1).map((t) => t.id);
    expect(tiles[0]).toEqual({ id: "main", width: 2, height: 2 });
    for (const id of narrow)
      expect(["onRepeat", "duo", "diversity", "binge", "session", "bookends"]).toContain(id);
  });

  it("widens cards when the few there are can't fill the rows", () => {
    expect(pack(["main"], 4)).toEqual([{ id: "main", width: 4, height: 2 }]);
    const tiles = pack(["main", "session"], 4);
    expect(holes(tiles, 4)).toBe(0);
  });
});
