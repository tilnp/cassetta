import { readFileSync } from "node:fs";

import { releaseNotes, type Block, type Inline, type Item } from "./changelog";

const real = readFileSync("../CHANGELOG.md", "utf8");

const FILE = "https://github.com/tilnp/cassetta/blob";

const changelog = `# Changelog

An introduction.

## [Unreleased]

- Not in a release yet, see [using](docs/usage.md#first-run).

## [1.2.3] - 2026-12-24

What it is about,
in two lines.

**Before you upgrade:**

- **Copy the database** first.
  - A part of it.
- Another step
  on two lines.

### Added

- **A thing,** see [running](docs/deploy.md) and [SemVer](https://semver.org/).
  - Nested, with \`code\`,
    on two lines.
    - Deeper.
  - Nested again.
- The last one.

After the list.

### Fixed

- Another.

## [1.2.2] - 2026-12-01

- Old.

[Unreleased]: https://github.com/tilnp/cassetta/compare/v1.2.3...main
[1.2.3]: https://github.com/tilnp/cassetta/releases/tag/v1.2.3
`;

const of = (text: string) => releaseNotes(`## [1.2.3] - 2026-12-24\n\n${text}\n`, "1.2.3");

// words is a text as the page shows it.
const words = (inlines: readonly Inline[]): string =>
  inlines
    .map((i) =>
      typeof i === "string" ? i : "code" in i ? i.code : words("strong" in i ? i.strong : i.label),
    )
    .join("");
const itemWords = ({ text, items = [] }: Item): string[] => [
  words(text),
  ...items.flatMap(itemWords),
];
const blockWords = (b: Block): string[] =>
  "heading" in b ? [b.heading] : "text" in b ? [words(b.text)] : b.list.flatMap(itemWords);

describe("releaseNotes", () => {
  it("reads a version's section, without what is for whoever runs the server", () => {
    expect(releaseNotes(changelog, "1.2.3")).toEqual([
      { text: ["What it is about, in two lines."] },
      { heading: "Added" },
      {
        list: [
          {
            text: [
              { strong: ["A thing,"] },
              " see ",
              { label: ["running"], href: `${FILE}/v1.2.3/docs/deploy.md` },
              " and ",
              { label: ["SemVer"], href: "https://semver.org/" },
              ".",
            ],
            items: [
              {
                text: ["Nested, with ", { code: "code" }, ", on two lines."],
                items: [{ text: ["Deeper."] }],
              },
              { text: ["Nested again."] },
            ],
          },
          { text: ["The last one."] },
        ],
      },
      { text: ["After the list."] },
      { heading: "Fixed" },
      { list: [{ text: ["Another."] }] },
    ]);
  });

  // The same choice as scripts/release.sh (notes_section) makes for the release's own notes.
  it("takes an rc's own section, or else what isn't released", () => {
    expect(releaseNotes(changelog, "1.2.2-rc.1")).toEqual([{ list: [{ text: ["Old."] }] }]);
    expect(releaseNotes(changelog, "1.3.0-rc.2")).toEqual([
      {
        list: [
          {
            text: [
              "Not in a release yet, see ",
              { label: ["using"], href: `${FILE}/v1.3.0-rc.2/docs/usage.md#first-run` },
              ".",
            ],
          },
        ],
      },
    ]);
  });

  it.each(["dev", "", "docker-test", "1.2", "1.2.4", "1.2.30", "1x2.3", "v1.2.3", "1.2.3-beta.1"])(
    "has nothing for the version %j",
    (version) => {
      expect(releaseNotes(changelog, version)).toBeNull();
    },
  );

  it("has nothing for a section without a text", () => {
    expect(of("")).toBeNull();
    expect(of("### Added")).toBeNull();
    expect(of("**Before you upgrade:**\n\n- Copy the database.")).toBeNull();
    expect(releaseNotes("## [Unreleased]\n\n## [1.2.3] - 2026-12-24\n\n- A.\n", "1.3.0-rc.1")).toBe(
      null,
    );
  });

  it("reads a file with Windows line ends", () => {
    expect(releaseNotes(changelog.replaceAll("\n", "\r\n"), "1.2.3")).toEqual(
      releaseNotes(changelog, "1.2.3"),
    );
  });

  it("leaves out everything from Before you upgrade to the next heading", () => {
    const after = "\n\n### Added\n\n- One.";
    for (const upgrade of [
      "**Before you upgrade from 0.1:**\n\n- One.\n- Two.",
      "**Before you upgrade:** copy it.",
      "**Before you upgrade:**\n- One.",
      "**Before you upgrade:**\n\nRead this.\n\n- One.\n\nAnd then:\n\n- Two.",
    ])
      expect(of(`An introduction.\n\n${upgrade}${after}`)).toEqual([
        { text: ["An introduction."] },
        { heading: "Added" },
        { list: [{ text: ["One."] }] },
      ]);
  });

  // Guests would read it: no build is better.
  it.each([
    "Intro line.\n**Before you upgrade:**\n\n- Step",
    "Before you upgrade:\n\n- Step",
    "### Before you upgrade\n\n- Step",
    "- **Before you upgrade:** step",
    "- One\n  - Before\n    you upgrade, step",
    "[Before you `x` upgrade](a.md) and before you upgrade",
  ])("refuses a section that says it in another way: %j", (text) => {
    expect(() => of(text)).toThrow("CHANGELOG.md");
  });

  // Blank lines between its items don't end a list, in Markdown either.
  it("leaves out all of that list, also with blank lines between its items", () => {
    expect(
      of(
        "**Before you upgrade:**\n\n- Copy the database.\n\n  - A part.\n\n- Remove the variable.\n\n### Added\n\n- One.\n\n- Two.",
      ),
    ).toEqual([{ heading: "Added" }, { list: [{ text: ["One."] }, { text: ["Two."] }] }]);
  });

  it("keeps bold and code within each other and within a link", () => {
    expect(of("**`a` and [b](https://b.example/)** [**c** `d`](https://c.example/)")).toEqual([
      {
        text: [
          { strong: [{ code: "a" }, " and ", { label: ["b"], href: "https://b.example/" }] },
          " ",
          { label: [{ strong: ["c"] }, " ", { code: "d" }], href: "https://c.example/" },
        ],
      },
    ]);
    expect(of("`**a** [b](c.md)`")).toEqual([{ text: [{ code: "**a** [b](c.md)" }] }]);
  });

  // Only https leaves Cassetta, and only a file of the repository is relative.
  it.each([
    "javascript:alert",
    "JavaScript:x",
    "data:text/html,x",
    "http://a.example/",
    "mailto:a@example.invalid",
    "//a.example/",
    "/settings",
    "#below",
  ])("makes no link to %s", (target) => {
    const notes = of(`See [this](${target}).`);
    expect(JSON.stringify(notes)).not.toContain("href");
    expect(notes?.flatMap(blockWords)[0]).toMatch(/^See (this|\[this\])/);
  });

  it("keeps names with an underscore, and stars in code", () => {
    const text = "A_B and a_b_c `*.a.example` <a_b>";
    expect(of(text)?.flatMap(blockWords)).toEqual([text.replaceAll("`", "")]);
  });

  it("keeps HTML as the text it is", () => {
    const html = `<img src=x onerror=alert(1)> <b>bold</b> </script> &amp;`;
    expect(of(html)).toEqual([{ text: [html] }]);
  });

  // What the page couldn't show would be read as something else: better no build than a wrong text.
  it.each([
    "```\ncode\n```",
    "1. One",
    "2. Two",
    "| a | b |",
    "> quoted",
    "#### Deeper",
    "* star",
    "![a](b.png)",
    " - One",
    "- One\n    - Two levels at once",
    "- One\n   - Three spaces",
    "- One\n  1. First\n  2. Second",
    "- One\n\n  A second paragraph",
    "A text\n| a | b |",
    "A text\n#### Deeper",
    "A text\n> quoted",
    "A text\n---",
    "A text\n```\ncode\n```",
    "An *emphasis*",
    "An _emphasis_",
    "A **bold without an end",
    "A `code without an end",
    "A [link][somewhere]",
    "A [link](https://a.example/ 'with a title')",
    "~~gone~~",
    "**bold with *emphasis* in it**",
    "An __important__ thing",
    "_see **this** now_",
    "_see `code`_",
    "_a [b](c.md)_",
    "~gone~",
    "a\\_b",
    "A line\\\nand another",
    "- One\n-\tTwo",
    "- One\n-\n- Two",
    "___",
    "Title\n--",
    "Title\n=",
    "a | b\n:--|--",
    "### The `code` of a heading\n\n- One",
    "### A **bold** heading\n\n- One",
  ])("refuses what it doesn't know: %j", (text) => {
    expect(() => of(text)).toThrow("CHANGELOG.md");
  });
});

// Every section there is, so that a release's build can't fail on one or show its markup.
describe("this repository's changelog", () => {
  const versions = [...real.matchAll(/^## \[(\d+\.\d+\.\d+)\]/gm)].map((m) => m[1] ?? "");

  it("has the versions released so far", () => {
    expect(versions).toContain("0.1.0");
    expect(versions.length).toBeGreaterThanOrEqual(6);
  });

  it.each([...versions, "999.0.0-rc.1"])("is read for %s, without a rest of markup", (version) => {
    const notes = releaseNotes(real, version);
    const shown = (notes ?? []).flatMap(blockWords);
    if (version === "999.0.0-rc.1") {
      // Right after a release nothing is there; else it is read like the others.
      const raw = (real.split("## [Unreleased]")[1] ?? "").split("\n## ")[0] ?? "";
      const said = raw.replace(/^\*\*Before you upgrade[^]*?(?=^### |$(?![^]))/m, "");
      expect(shown.length > 0).toBe(/^[^#\s]/m.test(said));
    } else expect(shown.length).toBeGreaterThan(2);
    for (const text of shown) {
      expect(text).not.toMatch(/\*\*|\]\(|^\s|\s$|\s{2}/);
      expect(text).not.toMatch(/before you upgrade/i);
      expect(text).not.toBe("");
    }
    expect(JSON.stringify(notes)).not.toMatch(/"href":"(?!https:\/\/)/);
  });
});
