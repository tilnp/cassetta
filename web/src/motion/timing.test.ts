import { resetTab, showTab } from "../test/render";
import { setMotion } from "../test/motion";
import { motionMs, moves } from "./timing";

afterEach(resetTab);

describe("motionMs", () => {
  it.each([
    ["900ms", 900],
    [" 900ms ", 900],
    [".9s", 900], // as the build writes it
    ["1.5s", 1500],
    ["0ms", 0],
    ["0s", 0],
    ["fast", 0],
  ])("reads %j as %d ms", (value, want) => {
    setMotion({ count: value });
    expect(motionMs("count")).toBe(want);
  });

  it("is 0 without a stylesheet", () => {
    expect(motionMs("count")).toBe(0);
  });
});

describe("moves", () => {
  it("only with a duration, and only in a tab that shows", () => {
    expect(moves("heatmap")).toBe(false);
    setMotion({ heatmap: "600ms" });
    expect(moves("heatmap")).toBe(true);
    expect(moves("count")).toBe(false);
    showTab(false);
    expect(moves("heatmap")).toBe(false);
    showTab(true);
    expect(moves("heatmap")).toBe(true);
  });
});
