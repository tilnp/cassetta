import { motionMs } from "./timing";

interface Counted {
  value: number;
  delay: number; // ms before it leaves 0
  draw: (n: number) => void;
  end: () => void; // it is there, or may not move any more
}

const running = new Map<Counted, number | null>(); // since which frame
let frame = 0;

// Fast first, then slower and slower.
const ease = (t: number) => 1 - (1 - t) ** 3;

function step(now: number) {
  const length = motionMs("count"); // read before anything is drawn; 0 once reduced motion is on
  for (const [c, since] of running) {
    if (since === null) running.set(c, now);
    const t = length > 0 ? (now - (since ?? now) - c.delay) / length : 1;
    if (t >= 1) {
      running.delete(c);
      c.end();
    } else if (t > 0) c.draw(c.value * ease(t));
  }
  frame = 0;
  follow();
}

// No frame comes in a hidden tab, so what counts there is done at once.
function hidden() {
  if (document.visibilityState !== "hidden") return;
  const all = [...running.keys()];
  running.clear();
  follow();
  for (const c of all) c.end();
}

// follow asks for the next frame while something counts, and for nothing otherwise.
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

// count takes a number from 0 to its value (--motion-count), all numbers of the page in the same frames. It returns what stops it.
export function count(counted: Counted): () => void {
  running.set(counted, null);
  follow();
  return () => {
    running.delete(counted);
    follow();
  };
}
