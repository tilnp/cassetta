import { safeNext } from "./next";

describe("safeNext", () => {
  it("keeps a path of this app", () => {
    expect(safeNext("/settings")).toBe("/settings");
    expect(safeNext("/import?x=1")).toBe("/import?x=1");
  });
  it("goes home for anything that could leave the app", () => {
    for (const v of [
      null,
      "",
      "settings",
      "//evil.example",
      "/\\evil.example",
      "https://evil.example",
    ]) {
      expect(safeNext(v)).toBe("/");
    }
  });
});
