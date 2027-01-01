import { frames, setMotion } from "../test/motion";
import { resetTab, showTab } from "../test/render";
import { count, move } from "./counting";

beforeEach(() => {
  setMotion({ count: "900ms" });
});
const started: (() => void)[] = [];
afterEach(() => {
  for (const stop of started.splice(0)) stop();
  resetTab();
});

function start(value: number, delay = 0) {
  const drawn: number[] = [];
  const end = vi.fn();
  const stop = count({ value, delay, draw: (n) => drawn.push(n), end });
  started.push(stop);
  return { drawn, end, stop };
}

it("goes up from 0, fast first, never above the value, and ends once", () => {
  const { asked, run } = frames();
  const c = start(1000);
  run(0);
  expect(c.drawn).toEqual([]);
  for (let ms = 50; ms <= 850; ms += 50) run(ms);
  expect(c.drawn).toHaveLength(17);
  expect(c.drawn).toEqual([...c.drawn].sort((a, b) => a - b));
  expect(c.drawn[8]).toBeCloseTo(875); // half the time
  expect(Math.max(...c.drawn)).toBeLessThan(1000);
  expect(c.end).not.toHaveBeenCalled();
  run(900);
  expect(c.end).toHaveBeenCalledOnce();
  expect(asked()).toBe(0);
});

it("starts with the first frame it gets, however late", () => {
  const { run } = frames();
  const c = start(1000);
  run(5000);
  run(5450);
  expect(c.drawn).toEqual([875]);
});

it("waits for its delay", () => {
  const { run } = frames();
  const c = start(1000, 300);
  run(0);
  run(300);
  expect(c.drawn).toEqual([]);
  run(750);
  expect(c.drawn).toEqual([875]);
  run(1199);
  expect(c.end).not.toHaveBeenCalled();
  run(1200);
  expect(c.end).toHaveBeenCalledOnce();
});

it("asks for one frame at a time for all numbers", () => {
  const { asked, run } = frames();
  const all = [start(10), start(20), start(30, 100)];
  expect(asked()).toBe(1);
  run(0);
  expect(asked()).toBe(1);
  run(900);
  expect(all.map((c) => c.end.mock.calls.length)).toEqual([1, 1, 0]);
  run(1000);
  expect(all[2]?.end).toHaveBeenCalledOnce();
  expect(asked()).toBe(0);
});

it("stops without a word when it is taken away, and leaves the others", () => {
  const { asked, run } = frames();
  const [one, other] = [start(10), start(20)];
  run(0);
  one.stop();
  run(450);
  expect(one.drawn).toEqual([]);
  expect(other.drawn).toHaveLength(1);
  other.stop();
  expect(asked()).toBe(0);
  expect(one.end).not.toHaveBeenCalled();
});

it("is done at once when the tab is hidden", () => {
  const { asked, run } = frames();
  const c = start(10);
  run(0);
  showTab(false);
  expect(c.end).toHaveBeenCalledOnce();
  expect(asked()).toBe(0);
});

it("is done with the next frame once nothing may move", () => {
  const { run } = frames();
  const c = start(10, 5000);
  run(0);
  setMotion({ count: "0ms" });
  run(16);
  expect(c.end).toHaveBeenCalledOnce();
});

it("ends what fails, tells about it, and goes on with the others", () => {
  const { run, asked } = frames();
  const told = vi.fn();
  vi.stubGlobal("reportError", told);
  const end = vi.fn();
  const error = new Error("can't draw");
  started.push(
    move({
      length: () => 900,
      delay: 0,
      draw: () => {
        throw error;
      },
      end,
    }),
  );
  const c = start(1000);
  run(0);
  run(450);
  expect(end).toHaveBeenCalledOnce();
  expect(told).toHaveBeenCalledExactlyOnceWith(error);
  expect(c.drawn).toEqual([875]);
  run(900);
  expect(c.end).toHaveBeenCalledOnce();
  expect(asked()).toBe(0);
});
