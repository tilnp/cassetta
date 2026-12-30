// @vitest-environment node
import { build, type Rolldown } from "vite";

// The built page (vite.config.ts, ADR-0035): the browser waits for the script that sets the theme, since it is a classic one in the head, and the strict
// Content-Security-Policy lets it run, since it is a file. The browser's side is in e2e/tests/theme.spec.ts.
describe("the built page", () => {
  let files: Rolldown.RolldownOutput["output"];
  let html: string;
  beforeAll(async () => {
    const built = await build({ root: "", logLevel: "silent", build: { write: false } });
    if (Array.isArray(built) || !("output" in built)) throw new Error("not one build");
    files = built.output;
    const page = files.find((f) => f.fileName === "index.html");
    html = page?.type === "asset" ? String(page.source) : "";
  }, 60_000);

  it("runs the theme's script before anything else, and has no inline one", () => {
    const tags = [...html.matchAll(/<(script|link)\b([^>]*)>([^<]*)/g)].map((m) => m.slice(1));
    expect(tags[0]?.[0]).toBe("script");
    expect(tags[0]?.[1]).toMatch(/^ src="\/assets\/theme-[\w-]{8}\.js"$/); // no type, async or defer
    expect(tags.filter(([tag, , text]) => tag === "script" && text?.trim())).toEqual([]);
    expect(html.indexOf("/assets/theme-")).toBeLessThan(html.indexOf("</head>"));
    expect(html).not.toContain("style=");
  });

  it("has the script as one small file without imports", () => {
    const name = /\/(assets\/theme-[\w-]+\.js)/.exec(html)?.[1];
    const script = files.find((f) => f.fileName === name);
    const code = script?.type === "asset" ? String(script.source) : "";
    expect(code).toContain("cassetta.theme");
    expect(code).not.toMatch(/\bimport\b|\bexport\b/);
    expect(code.length).toBeLessThan(8_000);
  });
});
