import { FILE_LIMIT, fileName, readThemeFile, themeFile } from "./file";
import { MAX_NAME } from "./own";

// Theme files (ADR-0035). What is imported may be anything: nothing gets in but a name and six colors.
const colors = {
  background: "#101010",
  surface: "#202020",
  border: "#303030",
  text: "#f0f0f0",
  mutedText: "#b0b0b0",
  accent: "#ff9050",
};
const good = { format: "cassetta-theme", version: 1, name: "Sunset", colors };
const file = (content: BlobPart) => new File([content], "theme.json");
const json = (v: unknown) => file(JSON.stringify(v));
const hidden = String.fromCodePoint(0x202e); // turns the writing direction around

describe("a theme file", () => {
  it("has the format, its version, the name and the six colors, and nothing else", async () => {
    const theme = { id: "00112233aabbccdd", name: "Sunset", colors };
    const text = await themeFile(theme).text();
    expect(JSON.parse(text)).toEqual(good);
    expect(await readThemeFile(file(text))).toEqual({ name: "Sunset", colors });
  });

  it("is read back whatever the name is", async () => {
    for (const name of [`"\\/<b>&'`, "\u{1f319} Žar", "\u{1f319}".repeat(MAX_NAME), "__proto__"])
      expect(await readThemeFile(themeFile({ name, colors }))).toEqual({ name, colors });
  });

  it("may start with a byte order mark", async () => {
    const bytes = new TextEncoder().encode(JSON.stringify(good));
    const marked = new Uint8Array([0xef, 0xbb, 0xbf, ...bytes]);
    expect(await readThemeFile(file(marked))).toEqual({ name: "Sunset", colors });
  });

  it.each<[string, BlobPart]>([
    ["nothing", ""],
    ["no JSON", "body { color: red }"],
    ["broken off JSON", JSON.stringify(good).slice(0, -1)],
    ["bytes that are no text", new Uint8Array([0x7b, 0xff, 0xfe, 0x7d])],
    ["null", "null"],
    ["a list", JSON.stringify([good])],
    ["a text", '"cassetta-theme"'],
    ["another format", JSON.stringify({ ...good, format: "other-theme" })],
    ["no format", JSON.stringify({ ...good, format: undefined })],
    ["no version", JSON.stringify({ ...good, version: undefined })],
    ["a text for the version", JSON.stringify({ ...good, version: "1" })],
    ["version 0", JSON.stringify({ ...good, version: 0 })],
    ["version 1.5", JSON.stringify({ ...good, version: 1.5 })],
    ["a member too many", JSON.stringify({ ...good, css: "*{display:none}" })],
    ["an id", JSON.stringify({ ...good, id: "00112233aabbccdd" })],
    ["__proto__", JSON.stringify(good).replace("{", '{"__proto__":{"polluted":1},')],
    ["no name", JSON.stringify({ ...good, name: undefined })],
    ["no colors", JSON.stringify({ ...good, colors: undefined })],
  ])("isn't one: %s", async (_, content) => {
    expect(await readThemeFile(file(content))).toBe("no-theme");
    expect(({} as Record<string, unknown>)["polluted"]).toBeUndefined();
  });

  it.each([2, 99, 1e300])(
    "of version %s is a newer Cassetta's, whatever else it holds",
    async (version) => {
      expect(await readThemeFile(json({ format: "cassetta-theme", version, shape: "new" }))).toBe(
        "newer",
      );
    },
  );

  it("is refused over 8 KiB, without being read", async () => {
    const big = json({ ...good, name: "x".repeat(FILE_LIMIT) });
    const read = vi.spyOn(big, "arrayBuffer");
    expect(await readThemeFile(big)).toBe("too-large");
    expect(read).not.toHaveBeenCalled();
    const padded = file(JSON.stringify(good).padEnd(FILE_LIMIT));
    expect(await readThemeFile(padded)).toEqual({ name: "Sunset", colors });
  });

  it("is said to be unreadable when the browser can't read it", async () => {
    const gone = json(good);
    vi.spyOn(gone, "arrayBuffer").mockRejectedValue(new DOMException("gone", "NotFoundError"));
    expect(await readThemeFile(gone)).toBe("unreadable");
  });

  it.each([
    "",
    " Sunset",
    "x".repeat(MAX_NAME + 1),
    `Sun${hidden}set`,
    "Sun\nset",
    7,
    null,
    ["Sunset"],
  ])("is refused with the name %j", async (name) => {
    expect(await readThemeFile(json({ ...good, name }))).toBe("name");
  });

  it.each([
    "red",
    "#fff",
    "#FF9050",
    "#ff905",
    "#ff90500",
    "#ff9050\n",
    " #ff9050",
    "url(https://example.com/x)",
    "#ff9050;background:url(//example.com)",
    "var(--color-bg)",
    "rgb(1 2 3)",
    "",
    16748624,
    null,
    ["#ff9050"],
    { toString: "#ff9050" },
  ])("is refused with the color %j", async (accent) => {
    expect(await readThemeFile(json({ ...good, colors: { ...colors, accent } }))).toBe("colors");
  });

  it("is refused with other colors than the six", async () => {
    const five = { ...colors, accent: undefined };
    const proto = JSON.stringify(good).replace(
      '"background"',
      '"__proto__":"#000000","background"',
    );
    for (const f of [
      json({ ...good, colors: five }),
      json({ ...good, colors: { ...colors, danger: "#ff0000" } }),
      json({ ...good, colors: Object.values(colors) }),
      file(proto),
    ])
      expect(await readThemeFile(f)).toBe("colors");
  });

  it("is named after the theme, with letters and digits only", () => {
    expect(fileName("Sunset")).toBe("cassetta-theme-Sunset.json");
    expect(fileName("../Žar & 2 / x.exe")).toBe("cassetta-theme-Žar-2-x-exe.json");
    expect(fileName("***")).toBe("cassetta-theme.json");
  });
});
