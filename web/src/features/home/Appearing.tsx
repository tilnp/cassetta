import { useLayoutEffect, useRef, type RefObject } from "react";

import { move } from "../../motion/counting";
import { motionMs } from "../../motion/timing";

// A square, its place in a row or column, and its corners, in px at the default root size (Heatmap.tsx).
const SQUARE = 11;
const CELL = 14;
const CORNER = 2;
const EDGE = 2; // the canvas reaches further than the grid, whose edge can be between two pixels; whole px, so a square is as sharp as the page's
const MORE = 2 * EDGE - (CELL - SQUARE); // so the canvas is this much more than its cells
const LEFT = 32; // the weekday labels and their gap

const rem = (px: number) => `${String(px / 16)}rem`;

// context is what a canvas is drawn with; an extension against tracking may give none, or refuse it with an error.
function context(canvas: HTMLCanvasElement) {
  try {
    return canvas.getContext("2d");
  } catch {
    return null;
  }
}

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
  root,
  grid,
  onEnd,
}: {
  days: readonly { week: number; weekday: number; level: number }[];
  weeks: number;
  root: () => number; // the root's font size, in px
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
    const c = canvas && context(canvas);
    if (!canvas || !c) {
      latest.current.onEnd();
      return;
    }
    const pixels = () => (root() / 16) * devicePixelRatio;
    const unit = pixels();
    canvas.width = Math.ceil((weeks * CELL + MORE) * unit);
    canvas.height = Math.ceil((7 * CELL + MORE) * unit);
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
      return other || getComputedStyle(canvas).color !== card || pixels() !== unit;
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
        const place = (i: number) => (i * CELL + EDGE + SQUARE / 2) * unit - size / 2;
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
        c.clearRect(0, 0, canvas.width, canvas.height); // this frame is painted before React takes the canvas out
      },
    });
  }, [weeks, root, grid]);
  return (
    <canvas
      ref={ref}
      aria-hidden="true"
      className="text-surface pointer-events-none absolute"
      style={{
        top: rem(-EDGE),
        left: rem(LEFT - EDGE),
        width: rem(weeks * CELL + MORE),
        height: rem(7 * CELL + MORE),
      }}
    />
  );
}
