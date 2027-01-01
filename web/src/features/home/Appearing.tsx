import { useLayoutEffect, useRef, type RefObject } from "react";

import { move } from "../../motion/counting";
import { motionMs } from "../../motion/timing";

// A square, its place in a row or column, and its corners, in px at the default root size (Heatmap.tsx).
const SQUARE = 11;
const CELL = 14;
const CORNER = 2;
const EDGE = (CELL - SQUARE) / 2; // the canvas reaches half a gap further than the grid, whose edge can be between two pixels
const LEFT = 32; // the weekday labels and their gap

const rem = (px: number) => `${String(px / 16)}rem`;

// easeOut is the stylesheet's ease-out, cubic-bezier(0, 0, 0.58, 1).
function easeOut(x: number): number {
  let low = 0;
  let high = 1;
  for (let i = 0; i < 12; i++) {
    const t = (low + high) / 2;
    if (1.74 * t ** 2 - 0.74 * t ** 3 < x) low = t;
    else high = t;
  }
  return 3 * low ** 2 - 2 * low ** 3;
}

// Appearing is how the heatmap's squares come in (docs/design.md, Motion): each fades in and grows from half its size around its center,
// week after week. The grid under it is complete from the start; this one canvas hides it, draws the squares on their way and lets each week
// through once it is there. An animation of each of the hundreds of squares took a slow phone twice as long for the page's first frame.
export function Appearing({
  days,
  weeks,
  scale,
  grid,
  onEnd,
}: {
  days: readonly { week: number; weekday: number; level: number }[];
  weeks: number;
  scale: number; // the root's font size to the default one
  grid: RefObject<HTMLElement | null>;
  onEnd: () => void;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const latest = useRef({ days, onEnd });
  useLayoutEffect(() => {
    latest.current = { days, onEnd };
  });
  useLayoutEffect(() => {
    const canvas = ref.current;
    const c = canvas?.getContext("2d");
    if (!canvas || !c) {
      latest.current.onEnd();
      return;
    }
    const unit = scale * devicePixelRatio;
    canvas.width = Math.ceil(weeks * CELL * unit);
    canvas.height = Math.ceil(7 * CELL * unit);
    const card = getComputedStyle(canvas).color;
    // The levels' colors, as the squares that are there have them.
    const look = () =>
      [0, 1, 2, 3, 4].map((level) => {
        const square = grid.current?.querySelector(`[data-level="${String(level)}"]`);
        return square && getComputedStyle(square).backgroundColor;
      });
    let colors = look();
    // Another theme or zoom meanwhile: the page's own squares have it at once.
    const changed = () => {
      const now = look();
      const other = now.some((color, i) => color && colors[i] && color !== colors[i]);
      colors = now;
      return other || getComputedStyle(canvas).color !== card || scale * devicePixelRatio !== unit;
    };
    c.fillStyle = card;
    c.fillRect(0, 0, canvas.width, canvas.height);

    const [square, step, last] = [
      motionMs("square"),
      motionMs("square-step"),
      motionMs("square-last"),
    ];
    const start = (week: number) => Math.min(week * step, last);
    const length = start(weeks - 1) + square;
    let through = 0; // the weeks that are there
    const draw = (t: number) => {
      const now = t * length;
      const week = (w: number) => [w * CELL * unit, 0, CELL * unit, canvas.height] as const;
      for (; through < weeks && now >= start(through) + square; through++)
        c.clearRect(...week(through));
      const grown: number[] = [];
      for (let w = through; w < weeks && now > start(w); w++) {
        grown[w] = easeOut((now - start(w)) / square);
        c.globalAlpha = 1;
        c.fillStyle = card;
        c.fillRect(...week(w));
      }
      for (const d of latest.current.days) {
        const g = grown[d.week];
        if (g === undefined) continue;
        const size = SQUARE * (0.5 + g / 2) * unit;
        const place = (i: number) => (i + 0.5) * CELL * unit - size / 2;
        c.globalAlpha = g;
        c.fillStyle = colors[d.level] ?? card;
        c.beginPath();
        c.roundRect(place(d.week), place(d.weekday), size, size, CORNER * (0.5 + g / 2) * unit);
        c.fill();
      }
    };
    return move({
      length: () => (motionMs("square") > 0 && !changed() ? length : 0),
      delay: 0,
      draw,
      end: () => {
        latest.current.onEnd();
      },
    });
  }, [weeks, scale, grid]);
  return (
    <canvas
      ref={ref}
      aria-hidden="true"
      className="text-surface pointer-events-none absolute"
      style={{
        top: rem(-EDGE),
        left: rem(LEFT - EDGE),
        width: rem(weeks * CELL),
        height: rem(7 * CELL),
      }}
    />
  );
}
