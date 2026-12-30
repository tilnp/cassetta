import { render, screen, within } from "@testing-library/react";

import { setRoot } from "../../test/releaseNotes";
import type { Block } from "./changelog";
import { NewIn } from "./NewIn";
import { readReleaseNotes } from "./releaseNotes";

const blocks: Block[] = [
  { text: ["What it is ", { strong: ["about"] }, "."] },
  { heading: "Added" },
  {
    list: [
      {
        text: [{ strong: ["A thing,"] }, " see ", { label: ["how"], href: "https://a.example/b" }],
        items: [{ text: ["Nested ", { code: "a/b" }] }, { text: ["Another"] }],
      },
      { text: ["The last <b>one</b> &amp; <script>alert(1)</script>"] },
    ],
  },
  { heading: "Fixed" },
  { list: [{ text: ["This"] }] },
];

describe("New in", () => {
  afterEach(() => {
    setRoot({});
  });

  it("shows what the running version changed, with its headings, lists and links", () => {
    setRoot({ server: "1.2.3", notes: { version: "1.2.3", blocks } });
    render(<NewIn />);
    const section = screen.getByRole("region", { name: "New in 1.2.3" });
    expect(
      within(section)
        .getAllByRole("heading")
        .map((h) => `${h.tagName} ${h.textContent}`),
    ).toEqual(["H2 New in 1.2.3", "H3 Added", "H3 Fixed"]);
    expect(within(section).getByText("about").tagName).toBe("STRONG");
    expect(within(section).getByText("a/b").tagName).toBe("CODE");
    const [added, nested, fixed] = within(section).getAllByRole("list");
    expect(added?.children).toHaveLength(2);
    expect(added?.children[0]).toContainElement(nested ?? null);
    expect(nested).toHaveTextContent("Nested a/bAnother");
    expect(fixed).toHaveTextContent("This");
    const link = within(section).getByRole("link", { name: "how" });
    expect(link).toHaveAttribute("href", "https://a.example/b");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("shows HTML as the text it is", () => {
    setRoot({ server: "1.2.3", notes: { version: "1.2.3", blocks } });
    const { container } = render(<NewIn />);
    expect(screen.getByText("The last <b>one</b> &amp; <script>alert(1)</script>")).toBeVisible();
    expect(container.querySelector("b, script")).toBeNull();
  });

  // A development build has none; a bundle built for another version says nothing about this one.
  it.each([
    ["no notes", { server: "1.2.3" }],
    ["a server without a version", { notes: { version: "1.2.3", blocks } }],
    ["another version's notes", { server: "1.2.4", notes: { version: "1.2.3", blocks } }],
    ["notes that aren't JSON", { server: "1.2.3", notes: "{" }],
    ["notes that are null", { server: "1.2.3", notes: null }],
    ["notes without a text", { server: "1.2.3", notes: { version: "1.2.3" } }],
    ["notes with an empty text", { server: "1.2.3", notes: { version: "1.2.3", blocks: [] } }],
  ])("is left out with %s", (_, root) => {
    setRoot(root);
    expect(readReleaseNotes()).toBeNull();
    const { container } = render(<NewIn />);
    expect(container).toBeEmptyDOMElement();
  });
});
