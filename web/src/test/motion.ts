import { act } from "@testing-library/react";

import type { Motion } from "../motion/timing";

// setMotion gives a test durations as the stylesheet has them (jsdom has none, so nothing moves there); the next test starts without.
export function setMotion(durations: Partial<Record<Motion, string>>) {
  for (const [name, value] of Object.entries(durations))
    document.documentElement.style.setProperty(`--motion-${name}`, value);
}

afterEach(() => {
  document.documentElement.removeAttribute("style");
  vi.unstubAllGlobals();
});

// frames holds the page's frames back: run draws the next one at a time in ms, asked is how many are waiting.
export function frames() {
  let id = 0;
  const waiting = new Map<number, FrameRequestCallback>();
  vi.stubGlobal("requestAnimationFrame", (f: FrameRequestCallback) => {
    waiting.set(++id, f);
    return id;
  });
  vi.stubGlobal("cancelAnimationFrame", (i: number) => waiting.delete(i));
  const run = (ms: number) => {
    const now = [...waiting.values()];
    waiting.clear();
    act(() => {
      for (const f of now) f(ms);
    });
  };
  return { asked: () => waiting.size, run };
}
