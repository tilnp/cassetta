// The cards of Rewind (ADR-0033) in the collage's order, main first; the others may move a little so that the rows fill.
export const CARDS = [
  "main",
  "topArtists",
  "coverWall",
  "topTracks",
  "topReleases",
  "breakdown",
  "discoveries",
  "climbers",
  "clock",
  "onRepeat",
  "comebacks",
  "milestones",
  "weekdays",
  "topDays",
  "duo",
  "diversity",
  "artistMilestones",
  "releaseMilestones",
  "trackMilestones",
  "deepDives",
  "loyal",
  "binge",
  "session",
  "bookends",
] as const;

export type CardId = (typeof CARDS)[number];
export type Columns = 4 | 2 | 1;

type Size = readonly [width: number, height: number];

// Tile is a card at the size it gets: how many columns wide and rows tall.
export interface Tile {
  id: CardId;
  width: number;
  height: number;
}

const LIST: Sizes = {
  4: [
    [2, 1],
    [1, 1],
  ],
  2: [[2, 1]],
};
const CHART: Sizes = {
  4: [
    [2, 1],
    [2, 2],
    [1, 1],
  ],
  2: [
    [2, 1],
    [2, 2],
  ],
};
const TOP: Sizes = {
  4: [
    [2, 2],
    [2, 1],
    [1, 1],
  ],
  2: [
    [2, 2],
    [2, 1],
  ],
};
const FACT: Sizes = {
  4: [
    [1, 1],
    [2, 1],
  ],
  2: [
    [1, 1],
    [2, 1],
  ],
};

type Sizes = Record<4 | 2, readonly Size[]>;

// SIZES are the sizes each card is made for, the preferred one first (docs/design.md, Rewind): on a phone only a card with a
// single fact is one column wide.
export const SIZES: Record<CardId, Sizes> = {
  main: { 4: [[2, 2]], 2: [[2, 2]] },
  topArtists: TOP,
  topReleases: TOP,
  topTracks: TOP,
  coverWall: {
    4: [
      [2, 2],
      [2, 1],
    ],
    2: [
      [2, 2],
      [2, 1],
    ],
  },
  breakdown: {
    4: [
      [2, 1],
      [4, 1],
      [2, 2],
    ],
    2: [[2, 1]],
  },
  discoveries: CHART,
  climbers: CHART,
  clock: CHART,
  weekdays: CHART,
  comebacks: LIST,
  deepDives: LIST,
  loyal: LIST,
  topDays: LIST,
  milestones: LIST,
  artistMilestones: LIST,
  releaseMilestones: LIST,
  trackMilestones: LIST,
  onRepeat: FACT,
  duo: FACT,
  diversity: FACT,
  binge: FACT,
  session: FACT,
  bookends: FACT,
};

// BUDGET bounds the search by steps, not by time, so the same cards always give the same layout.
const BUDGET = 20_000;

// pack chooses a size for each card and the order in which CSS Grid places them (dense, rows first) so that the rows fill
// without a hole; the main card is first. It fills the first empty place with the first card whose preferred size fits, else its
// second size, and goes back when the last row doesn't end full. If the few cards there are can't fill the rows at their sizes,
// a card may take a whole row. Pure: the same cards give the same tiles, in whatever order they come.
export function pack(cards: readonly CardId[], columns: Columns): Tile[] {
  const ids = CARDS.filter((id) => cards.includes(id));
  if (columns === 1) {
    return ids.map((id) => ({ id, width: 1, height: SIZES[id][2][0]?.[1] ?? 1 }));
  }
  const own = (id: CardId) => SIZES[id][columns];
  const tall = (id: CardId) => own(id)[0]?.[1] ?? 1;
  return (
    fill(ids, columns, own) ??
    fill(ids, columns, (id) => [...own(id), [columns, tall(id)]]) ??
    ids.map((id) => ({ id, width: columns, height: tall(id) }))
  );
}

// fill is the search: null when the rows can't be filled, or not within the budget. taken is, per column, the first free row.
function fill(
  ids: readonly CardId[],
  columns: number,
  sizes: (id: CardId) => readonly Size[],
): Tile[] | null {
  let steps = 0;
  const ranks = Math.max(...ids.map((id) => sizes(id).length));

  function search(left: readonly CardId[], taken: readonly number[]): Tile[] | null {
    const row = Math.min(...taken);
    if (left.length === 0) return taken.every((t) => t === row) ? [] : null;
    if (++steps > BUDGET) return null;
    const column = taken.indexOf(row);
    let gap = 1;
    while (column + gap < columns && taken[column + gap] === row) gap++;
    const candidates = left.length === ids.length ? left.slice(0, 1) : left; // the main card first
    for (let rank = 0; rank < ranks; rank++) {
      for (const id of candidates) {
        const size = sizes(id)[rank];
        if (!size || size[0] > gap) continue;
        const [width, height] = size;
        const rest = search(
          left.filter((x) => x !== id),
          taken.map((t, c) => (c >= column && c < column + width ? row + height : t)),
        );
        if (rest) return [{ id, width, height }, ...rest];
      }
    }
    return null;
  }

  return search(ids, Array<number>(columns).fill(0));
}
