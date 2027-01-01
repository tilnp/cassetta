import { motionMs } from "./timing";

interface Moving {
  length: () => number; // ms; read before each frame, 0 once reduced motion is on
  delay: number; // ms before it leaves the start
  draw: (t: number) => void; // how much of the length is over: more than 0, less than 1
  end: () => void; // it is there, or may not move any more
}

const running = new Map<Moving, number | null>(); // since which frame
let frame = 0;

// Fast first, then slower and slower.
const ease = (t: number) => 1 - (1 - t) ** 3;

function step(now: number) {
  // All lengths are read before anything is drawn.
  const lengths = [...running].map(([c, since]) => [c, since, c.length()] as const);
  for (const [c, since, length] of lengths) {
    if (!running.has(c)) continue; // stopped by one before it
    if (since === null) running.set(c, now);
    let t = length > 0 ? (now - (since ?? now) - c.delay) / length : 1;
    try {
      if (t > 0 && t < 1) c.draw(t);
    } catch (e) {
      t = 1; // what is under it is complete, and the others go on
      reportError(e);
    }
    if (t >= 1) {
      running.delete(c);
      c.end();
    }
  }
  frame = 0;
  follow();
}

// No frame comes in a hidden tab, so what moves there is done at once.
function hidden() {
  if (document.visibilityState !== "hidden") return;
  const all = [...running.keys()];
  running.clear();
  follow();
  for (const c of all) c.end();
}

// follow asks for the next frame while something moves, and for nothing otherwise.
function follow() {
  if (running.size > 0) {
    frame ||= requestAnimationFrame(step);
    addEventListener("visibilitychange", hidden);
  } else {
    cancelAnimationFrame(frame);
    frame = 0;
    removeEventListener("visibilitychange", hidden);
  }
}

// move draws something frame by frame, everything of the page in the same frames. It returns what stops it.
export function move(moving: Moving): () => void {
  running.set(moving, null);
  follow();
  return () => {
    running.delete(moving);
    follow();
  };
}

// count takes a number from 0 to its value (--motion-count).
export function count({
  value,
  draw,
  ...rest
}: Omit<Moving, "length" | "draw"> & { value: number; draw: (n: number) => void }): () => void {
  return move({
    ...rest,
    length: () => motionMs("count"),
    draw: (t) => {
      draw(value * ease(t));
    },
  });
}
