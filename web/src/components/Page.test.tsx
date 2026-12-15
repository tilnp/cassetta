import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";

import { AppShell } from "./AppShell";
import { Page } from "./Page";

// docs/design.md (Content): main is the content's width (87.5 rem, growing past a 1920 px window); the overview uses
// all of it, every other page keeps its body within 75 rem, centred; the overview's h1 is visually hidden.
describe("Page", () => {
  it("keeps a page's body within 75 rem, centred, under a visible h1", () => {
    render(
      <MemoryRouter>
        <Page title="Settings">body</Page>
      </MemoryRouter>,
    );
    const h1 = screen.getByRole("heading", { level: 1, name: "Settings" });
    expect(h1).not.toHaveClass("sr-only");
    const root = h1.closest("[data-page]");
    expect(root).toHaveClass("mx-auto", "max-w-300");
    expect(document.title).toBe("Settings · Cassetta");
  });

  it("gives a wide page the whole width and a visually hidden h1", () => {
    render(
      <MemoryRouter>
        <Page title="Overview" wide>
          body
        </Page>
      </MemoryRouter>,
    );
    const h1 = screen.getByRole("heading", { level: 1, name: "Overview" });
    expect(h1).toHaveClass("sr-only");
    const root = h1.closest("[data-page]");
    expect(root).not.toHaveClass("max-w-300");
    expect(document.title).toBe("Overview · Cassetta");
  });

  it("sits in a main as wide as the content", () => {
    render(
      <MemoryRouter>
        <AppShell nav={null} version="dev">
          <Page title="Overview" wide />
        </AppShell>
      </MemoryRouter>,
    );
    expect(screen.getByRole("main")).toHaveClass("max-w-content", "mx-auto");
    expect(screen.getByRole("contentinfo")).toHaveClass("max-w-content");
  });
});
