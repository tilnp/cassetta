import type { Motion } from "../motion/timing";

// setMotion gives a test durations as the stylesheet has them (jsdom has none, so nothing moves there); the next test starts without.
export function setMotion(durations: Partial<Record<Motion, string>>) {
  for (const [name, value] of Object.entries(durations))
    document.documentElement.style.setProperty(`--motion-${name}`, value);
}

afterEach(() => {
  document.documentElement.removeAttribute("style");
});
