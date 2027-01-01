import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type ReactNode,
  type RefObject,
} from "react";

import { Skeleton } from "../../components/ui";
import { Entrance } from "../../motion/Count";
import { move } from "../../motion/counting";
import { motionMs, moves } from "../../motion/timing";
import { CARDS, pack, type CardId, type Columns, type Tile } from "./pack";

// Room is what a card gets: its size in columns and rows, whether it is wide (28 rem or more), so it can set its parts side by
// side, and how many rem wide what is in it can be.
export interface Room {
  width: number;
  height: number;
  wide: boolean;
  inner: number;
}

export type Cards = Partial<Record<CardId, ((room: Room) => ReactNode) | undefined>>;

const GAP = 1; // rem, the space between cards
const FRAME = 2.125; // rem, a card's padding and border, both sides (RewindCard)

// layoutFor is the collage's columns for its width in rem (docs/design.md, Rewind) and how wide one is: 4 from 56 rem, 2 on
// tablets and phones, 1 where the window is narrower than about 340 px.
export function layoutFor(width: number): { columns: Columns; column: number } {
  const columns = width >= 56 ? 4 : width >= 19.25 ? 2 : 1;
  return { columns, column: (width - GAP * (columns - 1)) / columns };
}

// useLayout measures the collage before the first paint and whenever it resizes; where nothing is laid out (jsdom) it is a
// desktop's.
function useLayout(ref: RefObject<HTMLDivElement | null>) {
  const [width, setWidth] = useState(75);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => {
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
      if (el.clientWidth > 0) setWidth(el.clientWidth / rem);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [ref]);
  return layoutFor(width);
}

const COLUMNS: Record<Columns, string> = { 4: "grid-cols-4", 2: "grid-cols-2", 1: "grid-cols-1" };
const WIDTH: Record<number, string> = { 1: "col-span-1", 2: "col-span-2", 4: "col-span-4" };
const HEIGHT: Record<number, string> = { 1: "row-span-1", 2: "row-span-2" };

function Grid({
  ids,
  entrance,
  children,
}: {
  ids: readonly CardId[];
  entrance?: boolean;
  children: (tile: Tile, room: Room) => ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const { columns, column } = useLayout(ref);
  const key = ids.join();
  // Once the last card is in, or nothing may move any more, the entrance is over: a card that changes its place later (another width, one
  // more card) is put into the page anew, which would start its animation again, and so would motion that is switched on again.
  const [entered, setEntered] = useState(() => !entrance || !moves("enter"));
  const [first] = useState(ids.length);
  useEffect(() => {
    if (entered) return;
    return move({
      length: () => motionMs("enter"),
      delay: (first - 1) * motionMs("card-step"),
      draw: () => undefined, // the stylesheet does
      end: () => {
        setEntered(true);
      },
    });
  }, [entered, first]);
  const tiles = useMemo(() => pack(key.split(",") as CardId[], columns), [key, columns]);
  return (
    // The tiles' order is the one they are read in; the browser puts each where pack did (pack.test.ts).
    <div
      ref={ref}
      data-collage={columns}
      data-entrance={entrance ? (entered ? "done" : "in") : undefined}
      className={`grid auto-rows-[11rem] grid-flow-row-dense gap-4 ${COLUMNS[columns]}`}
    >
      {tiles.map((t, i) => {
        const across = t.width * column + (t.width - 1) * GAP;
        return (
          <div
            key={t.id}
            data-card={t.id}
            data-geometry={t.id === "main" ? "rewind-main" : undefined}
            // Its place in the entrance, from which the stylesheet has its delay.
            style={entrance ? ({ "--card": i } as CSSProperties) : undefined}
            className={`min-w-0 ${WIDTH[t.width] ?? ""} ${HEIGHT[t.height] ?? ""}`}
          >
            <Entrance value={entered ? null : i}>
              {children(t, {
                width: t.width,
                height: t.height,
                wide: across >= 28,
                inner: across - FRAME,
              })}
            </Entrance>
          </div>
        );
      })}
    </div>
  );
}

// Collage lays the cards out without holes (pack), each at the size it gets; one that is absent leaves none. They come in one after another.
export function Collage({ cards }: { cards: Cards }) {
  return (
    <Grid ids={CARDS.filter((id) => cards[id])} entrance>
      {(tile, room) => cards[tile.id]?.(room)}
    </Grid>
  );
}

const LOADING = CARDS.slice(0, 5); // the main card and the four large ones after it

// CollageSkeleton is the loading layout: the main card's place and a few others. Which cards a period has isn't known yet.
export function CollageSkeleton() {
  return (
    <Grid ids={LOADING}>
      {() => <Skeleton name="rewind-card" className="size-full rounded-lg" />}
    </Grid>
  );
}

// RewindCard is a card's frame: its title, on two lines where it has no room on one, over content that takes the rest.
export function RewindCard({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className="border-border bg-surface flex size-full flex-col overflow-hidden rounded-lg border p-4"
    >
      <h2 id={id} className="mb-2 text-[0.9375rem] leading-5 font-semibold">
        {title}
      </h2>
      <div className="flex min-h-0 min-w-0 flex-1 flex-col">{children}</div>
    </section>
  );
}
