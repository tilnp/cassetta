import { render, screen, within } from "@testing-library/react";

import type { Schemas } from "../../../api/client";
import { said } from "../../../test/text";
import type { Room } from "../Collage";
import { CoverWall, wallFor } from "./CoverWall";

const releases: Schemas["RewindRelease"][] = Array.from({ length: 18 }, (_, i) => ({
  id: i + 1,
  name: `Album ${String(i + 1)}`,
  cover: { small: `/s${String(i + 1)}`, large: `/l${String(i + 1)}` },
  artist: { id: 1, name: "Someone" },
  compilation: false,
}));

const ROOMS: [string, Room][] = [
  ["large", { width: 2, height: 2, wide: true, inner: 34.875 }],
  ["large on a phone", { width: 2, height: 2, wide: false, inner: 20 }],
  ["flat", { width: 2, height: 1, wide: true, inner: 34.875 }],
  ["flat on a phone", { width: 2, height: 1, wide: false, inner: 20 }],
  ["one column", { width: 1, height: 2, wide: false, inner: 14 }],
  ["a whole row", { width: 4, height: 2, wide: true, inner: 71.5 }],
];

describe.each(ROOMS)("the cover wall, %s", (_, room) => {
  it("fills every cell with no more covers than there are, the most played larger", () => {
    for (let n = 9; n <= 18; n++) {
      const { grid, sides } = wallFor(n, room);
      const [columns, rows] = (grid.match(/\d+/g) ?? []).map(Number) as [number, number];
      expect(sides.length).toBeLessThanOrEqual(n);
      expect(sides.reduce((cells, side) => cells + side * side, 0)).toBe(columns * rows);
      expect([...sides].sort((a, b) => b - a)).toEqual(sides);
      expect(sides[0]).toBeGreaterThan(1);
    }
  });

  it("shows covers without a number, named for screen readers and on hover", () => {
    render(<CoverWall releases={releases} room={room} />);
    const items = within(screen.getByRole("region", { name: "Cover wall" })).getAllByRole(
      "listitem",
    );
    expect(items.map(said).slice(0, 2)).toEqual(["Album 1, Someone", "Album 2, Someone"]);
    expect(items[0]).toHaveAttribute("title", "Album 1, Someone");
    expect(items[0]?.querySelector("img")).toHaveAttribute("src", "/l1");
    expect(document.body.textContent).not.toMatch(/play/);
  });
});
