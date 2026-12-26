import { useId } from "react";

import type { Schemas } from "../../../api/client";
import type { Room } from "../Collage";
import { Art } from "./parts";

interface Wall {
  grid: string;
  // sides are the covers' sides in cells, the most played first; together they fill the grid.
  sides: number[];
}

const ones = (n: number) => Array<number>(n).fill(1);

// wallFor chooses the grid for a card's room and how many of its cells a side each cover takes: the most played are larger, and
// no cell stays empty. It shows as many of the n covers (at least 9, ADR-0033) as fill it.
export function wallFor(n: number, { width, height, wide }: Room): Wall {
  if (width > 2 || (height === 1 && wide)) {
    const grid = "grid-cols-8 grid-rows-2";
    if (n >= 13) return { grid, sides: [2, ...ones(12)] };
    if (n >= 10) return { grid, sides: [2, 2, ...ones(8)] };
    return { grid, sides: [2, 2, 2, ...ones(4)] };
  }
  if (height === 1) return { grid: "grid-cols-4 grid-rows-2", sides: [2, ...ones(4)] };
  if (wide) {
    const grid = "grid-cols-6 grid-rows-3";
    if (n >= 15) return { grid, sides: [2, ...ones(14)] };
    if (n >= 12) return { grid, sides: [2, 2, ...ones(10)] };
    return { grid, sides: [2, 2, 2, ...ones(6)] };
  }
  const grid = "grid-cols-4 grid-rows-4";
  if (n >= 13) return { grid, sides: [2, ...ones(12)] };
  if (n >= 10) return { grid, sides: [2, 2, ...ones(8)] };
  return { grid: "grid-cols-6 grid-rows-6", sides: [3, 3, 3, 2, ...ones(5)] };
}

const SIDE: Record<number, string> = {
  1: "",
  2: "col-span-2 row-span-2",
  3: "col-span-3 row-span-3",
};

// CoverWall is the covers of the most played albums, edge to edge, the most played larger, without a number. Its title and the
// albums' names are for screen readers; a name also shows on hover.
export function CoverWall({
  releases,
  room,
}: {
  releases: Schemas["RewindRelease"][];
  room: Room;
}) {
  const id = useId();
  const { grid, sides } = wallFor(releases.length, room);
  return (
    <section
      aria-labelledby={id}
      className="border-border bg-surface size-full overflow-hidden rounded-lg border"
    >
      <h2 id={id} className="sr-only">
        Cover wall
      </h2>
      <ol className={`grid size-full grid-flow-row-dense ${grid}`}>
        {sides.map((side, i) => {
          const r = releases[i];
          if (!r) return null;
          const name = `${r.name}, ${r.artist.name}`;
          return (
            <li key={r.id} title={name} className={`relative ${SIDE[side] ?? ""}`}>
              <Art of={r} className="absolute! inset-0 rounded-none" />
              <span className="sr-only">{name}</span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
