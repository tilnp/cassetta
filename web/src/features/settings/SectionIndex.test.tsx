import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";

import { SectionIndex } from "./SectionIndex";

const sections = [
  { id: "appearance", label: "Appearance" },
  { id: "sync", label: "Sync" },
  { id: "data", label: "Data" },
];

// docs/design.md (Settings): on phones the index is a horizontal row that scrolls; the current tab is scrolled fully
// into it whenever it changes (a tap, a key, the page's load), smoothly unless reduced motion (the CSS's
// scroll-behavior, which the reduced-motion rule turns off).
describe("SectionIndex", () => {
  const scrolled: { el: Element; options: unknown }[] = [];
  beforeEach(() => {
    scrolled.length = 0;
    Element.prototype.scrollIntoView = function (this: Element, options?: unknown) {
      scrolled.push({ el: this, options });
    };
  });

  it("scrolls the current tab into the row, and again when it changes", () => {
    const { rerender } = render(
      <MemoryRouter>
        <SectionIndex sections={sections} current="data" />
      </MemoryRouter>,
    );
    expect(scrolled).toEqual([
      {
        el: screen.getByRole("link", { name: "Data" }),
        options: { block: "nearest", inline: "nearest" },
      },
    ]);
    rerender(
      <MemoryRouter>
        <SectionIndex sections={sections} current="sync" />
      </MemoryRouter>,
    );
    expect(scrolled.map(({ el }) => el)).toEqual([
      screen.getByRole("link", { name: "Data" }),
      screen.getByRole("link", { name: "Sync" }),
    ]);
  });

  it("scrolls smoothly by its CSS, so reduced motion makes it instant", () => {
    render(
      <MemoryRouter>
        <SectionIndex sections={sections} current="data" />
      </MemoryRouter>,
    );
    expect(screen.getByRole("list")).toHaveClass("scroll-smooth");
  });
});
