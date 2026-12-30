// @vitest-environment node
import { readFileSync } from "node:fs";

import { build } from "vite";

import { releaseNotes } from "./changelog";

// The built page has the notes of the version it is built for (vite.config.ts), as JSON beside the server's own element, so nothing
// is fetched for them.
async function page(version?: string): Promise<string> {
  vi.stubEnv("CASSETTA_BUILD_VERSION", version);
  const built = await build({ root: "", logLevel: "silent", build: { write: false } });
  if (Array.isArray(built) || !("output" in built)) throw new Error("not one build");
  const html = built.output.find((f) => f.fileName === "index.html");
  return html?.type === "asset" ? String(html.source) : "";
}

const element = /<script type="application\/json" id="cassetta-release-notes">([^<]*)<\/script>/;

describe("the built page's release notes", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("are the version's, in the head, after the theme's script", async () => {
    const html = await page("0.6.0");
    const json = element.exec(html)?.[1] ?? "";
    expect(JSON.parse(json)).toEqual({
      version: "0.6.0",
      blocks: releaseNotes(readFileSync("../CHANGELOG.md", "utf8"), "0.6.0"),
    });
    expect(html.indexOf(json)).toBeLessThan(html.indexOf("</head>"));
    expect(html.indexOf(json)).toBeGreaterThan(html.indexOf("/assets/theme-"));
    expect(html.match(/<\/head>/g)).toHaveLength(1);
  }, 60_000);

  it.each([undefined, "", "dev", "0.0.1"])(
    "aren't there for the version %s",
    async (version) => {
      expect(await page(version)).not.toContain("cassetta-release-notes");
    },
    60_000,
  );
});
