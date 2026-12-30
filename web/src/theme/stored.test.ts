import { AUTOMATIC, BUILT_IN } from "./builtin";
import type { Colors } from "./colors";
import type { OwnTheme } from "./own";
import {
  ADMIN_KEY,
  CHOICE_KEY,
  OWN_KEY,
  readAdminLook,
  readChoice,
  readOwn,
  SCHEME_KEY,
  storeAdminLook,
  storeChoice,
  storedLook,
  storeOwn,
} from "./stored";

const colors: Colors = {
  background: "#101010",
  surface: "#202020",
  border: "#303030",
  text: "#f0f0f0",
  mutedText: "#b0b0b0",
  accent: "#80c0ff",
};
const sunset: OwnTheme = { id: "00112233aabbccdd", name: "Sunset", colors };

afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});

describe("the theme chosen in this browser", () => {
  it("is Automatic when nothing is stored", () => {
    expect(readChoice()).toBe(AUTOMATIC);
    expect(storedLook()).toBe(AUTOMATIC);
  });

  it.each([
    ["light", "default-light"],
    ["dark", "default-dark"],
    ["sepia", AUTOMATIC],
  ])("carries over the switch of 0.6: %s", (scheme, want) => {
    localStorage.setItem(SCHEME_KEY, scheme);
    expect(readChoice()).toBe(want);
    expect(localStorage.getItem(SCHEME_KEY)).toBe(scheme); // still there for 0.6
  });

  it("wins over the old switch, Automatic too", () => {
    localStorage.setItem(SCHEME_KEY, "dark");
    storeChoice(AUTOMATIC);
    expect(readChoice()).toBe(AUTOMATIC);
    storeChoice("moss");
    expect(readChoice()).toBe("moss");
  });

  it("can be every built-in theme", () => {
    for (const { id } of BUILT_IN) {
      storeChoice(id);
      expect(storedLook()).toBe(id);
    }
  });

  it("can be an own theme, whose colors the page gets", () => {
    storeOwn([sunset]);
    storeChoice(sunset.id);
    expect(readChoice()).toBe(sunset.id);
    expect(storedLook()).toEqual(colors);
  });

  it.each(["constructor", "", "Midnight", sunset.id])("is Automatic for %j, no theme", (v) => {
    localStorage.setItem(SCHEME_KEY, "dark");
    localStorage.setItem(CHOICE_KEY, v);
    expect(storedLook()).toBe(AUTOMATIC);
  });
});

describe("the own themes in this browser", () => {
  it.each([
    ["not JSON", "[{"],
    ["no list", '{"0":1}'],
    ["null", "null"],
  ])("are none in a damaged store: %s", (_, v) => {
    localStorage.setItem(OWN_KEY, v);
    expect(readOwn()).toEqual([]);
  });

  it.each<[string, object]>([
    ["another member", { ...sunset, css: "x" }],
    ["no name", { id: sunset.id, colors }],
    ["a blank name", { ...sunset, name: " " }],
    ["a name with space around it", { ...sunset, name: "Sunset " }],
    ["a name with a hidden character", { ...sunset, name: "Sun\u202eset" }],
    ["a name of 41 characters", { ...sunset, name: "x".repeat(41) }],
    ["an id of another form", { ...sunset, id: "midnight" }],
    ["a color in words", { ...sunset, colors: { ...colors, accent: "red" } }],
    ["CSS in a color", { ...sunset, colors: { ...colors, accent: "url(https://example.com)" } }],
    ["a short color", { ...sunset, colors: { ...colors, accent: "#fff" } }],
    ["another color", { ...sunset, colors: { ...colors, danger: "#ff0000" } }],
    ["a missing color", { ...sunset, colors: { background: "#101010" } }],
    ["unreadable text", { ...sunset, colors: { ...colors, text: "#111111" } }],
  ])("leave out one with %s, and keep the others", (_, bad) => {
    localStorage.setItem(OWN_KEY, JSON.stringify([bad, { ...sunset, id: "ffffffffffffffff" }]));
    expect(readOwn().map((t) => t.id)).toEqual(["ffffffffffffffff"]);
  });

  it("take a name of 40 characters, however many bytes each has", () => {
    const name = "😀".repeat(40);
    storeOwn([{ ...sunset, name }]);
    expect(readOwn()[0]?.name).toBe(name);
  });

  it("are at most 20, each id once", () => {
    const many = Array.from({ length: 25 }, (_, i) => ({
      ...sunset,
      id: i.toString(16).padStart(16, "0"),
    }));
    localStorage.setItem(OWN_KEY, JSON.stringify([many[0], ...many]));
    expect(readOwn().map((t) => t.id)).toEqual(many.slice(0, 20).map((t) => t.id));
  });
});

describe("the copy of the admin's look", () => {
  it("comes before the browser's own choice, until it is removed", () => {
    storeChoice("moss");
    storeAdminLook("rose");
    expect(storedLook()).toBe("rose");
    storeAdminLook(colors);
    expect(storedLook()).toEqual(colors);
    storeAdminLook(undefined);
    expect(storedLook()).toBe("moss");
    expect(localStorage.getItem(ADMIN_KEY)).toBeNull();
  });

  it.each(['"nothing"', "7", "{}", '{"background":"red"}', "{"])("is none when it is %s", (v) => {
    localStorage.setItem(ADMIN_KEY, v);
    expect(readAdminLook()).toBeUndefined();
  });
});

it("a browser that refuses storage has Automatic, and says that it keeps nothing", () => {
  const denied = () => {
    throw new DOMException("denied", "SecurityError");
  };
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(denied);
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(denied);
  vi.spyOn(Storage.prototype, "removeItem").mockImplementation(denied);
  expect(storedLook()).toBe(AUTOMATIC);
  expect(readOwn()).toEqual([]);
  expect(storeChoice("moss")).toBe(false);
  expect(storeOwn([sunset])).toBe(false);
  expect(storeAdminLook(undefined)).toBe(false);
});
