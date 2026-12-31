import type { Schemas } from "../api/client";
import { viewer } from "../test/handlers";
import { PLACES, SHORTCUTS, shortcutsOf } from "./registry";

const chord = (s: { key: string; shift?: boolean }) =>
  `${s.shift ? "Shift+" : ""}${s.key.toLowerCase()}`;

describe("the registry of keyboard shortcuts", () => {
  // Changing a key: its line in registry.ts, its line here, and the table in docs/usage.md (ADR-0036).
  it("has these keys", () => {
    expect(Object.fromEntries(SHORTCUTS.map((s) => [s.id, chord(s)]))).toEqual({
      "page.overview": "o",
      "page.rewind": "r",
      "page.settings": "s",
      "page.about": "a",
      list: "?",
      "overview.previous": "arrowleft",
      "overview.next": "arrowright",
      "rewind.previous": "arrowleft",
      "rewind.next": "arrowright",
      "rewind.longer": "Shift+arrowup",
      "rewind.shorter": "Shift+arrowdown",
      "settings.previous": "Shift+arrowup",
      "settings.next": "Shift+arrowdown",
    });
  });

  it("has no key twice on a page, those of every page included", () => {
    for (const { place } of PLACES) {
      const keys = SHORTCUTS.filter((s) => s.place === place || s.place === "every").map(chord);
      expect(new Set(keys).size, `${place}: ${keys.join(" ")}`).toBe(keys.length);
    }
  });

  it("has each shortcut in a place that the list shows, with a text of its own there", () => {
    expect(new Set(SHORTCUTS.map((s) => s.place))).toEqual(new Set(PLACES.map((p) => p.place)));
    const texts = SHORTCUTS.map((s) => `${s.place}: ${s.text}`);
    expect(new Set(texts).size).toBe(texts.length);
  });

  it("has every letter in lower case: Caps Lock makes no difference, Shift would", () => {
    for (const { key } of SHORTCUTS) if (key.length === 1) expect(key).toBe(key.toLowerCase());
  });
});

describe("which shortcuts a viewer has", () => {
  const ids = (v: Partial<Schemas["Viewer"]> | undefined) =>
    shortcutsOf(v && viewer(v)).map((s) => s.id);
  const month = { kind: "month", from: "2025-01" } as const;
  const all = { kind: "all-time", from: null } as const;

  it("is all of them for who may use everything", () => {
    expect(ids({ rewind: [month, all] })).toEqual(SHORTCUTS.map((s) => s.id));
  });

  it("is what every viewer has, while the viewer isn't known", () => {
    expect(ids(undefined)).toEqual([
      "page.overview",
      "page.settings",
      "page.about",
      "list",
      "settings.previous",
      "settings.next",
    ]);
  });

  it("leaves Rewind out where it is closed", () => {
    expect(ids({ rewind: [] }).filter((id) => id.includes("rewind"))).toEqual([]);
  });

  it("leaves out the steps where only all time is open, and the kinds where there is one", () => {
    const rewind = (r: Schemas["Viewer"]["rewind"]) =>
      ids({ rewind: r }).filter((id) => id.startsWith("rewind"));
    expect(rewind([all])).toEqual([]);
    expect(rewind([month])).toEqual(["rewind.previous", "rewind.next"]);
  });

  it.each<[Schemas["TimeframeKind"][], boolean]>([
    [[], false],
    [["all-time"], false],
    [["custom"], false],
    [["week", "month"], false], // Rewind's
    [["last-30-days", "all-time"], true],
    [["all-time", "custom"], true], // from Custom back to All
  ])("steps through the time frames of %j: %s", (timeframes, want) => {
    expect(ids({ timeframes }).includes("overview.next")).toBe(want);
    expect(ids({ timeframes }).includes("overview.previous")).toBe(want);
  });
});
