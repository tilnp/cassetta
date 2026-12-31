import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";

import { AppShell } from "./AppShell";

function renderShell(ui: ReactNode) {
  return render(<MemoryRouter>{ui}</MemoryRouter>);
}

// docs/design.md: the banner is a header holding the brand mark; the navigation is its own landmark beside it.
describe("AppShell", () => {
  // No footer (owner, 2026-12-15): the version is on the About page.
  it("renders the banner, navigation and main landmarks, no footer", () => {
    renderShell(
      <AppShell nav={<a href="/settings">Settings</a>}>
        <h1>Page</h1>
      </AppShell>,
    );
    const banner = screen.getByRole("banner");
    expect(within(banner).getByRole("link", { name: "Cassetta" })).toHaveAttribute("href", "/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(banner).not.toContainElement(nav);
    expect(nav).toContainElement(screen.getByRole("link", { name: "Settings" }));
    expect(screen.getByRole("main")).toContainElement(
      screen.getByRole("heading", { name: "Page" }),
    );
    expect(screen.queryByRole("contentinfo")).toBeNull();
    expect(document.querySelector("footer")).toBeNull();
  });

  it("starts with a skip link to the main content", () => {
    renderShell(<AppShell nav={null} />);
    const skip = screen.getByRole("link", { name: "Skip to content" });
    expect(skip).toHaveAttribute("href", "#main");
    expect(screen.getByRole("main")).toHaveAttribute("id", "main");
    expect(document.body.querySelector("a")).toBe(skip);
  });

  // The browser's own jump would add an entry to the history that the router doesn't know, so Back to it couldn't be held (ADR-0005).
  it("moves the focus to the content without an entry in the history", async () => {
    const scrolled = vi.spyOn(Element.prototype, "scrollIntoView");
    renderShell(<AppShell nav={null} />);
    const before = [window.location.href, window.history.length];
    await userEvent.click(screen.getByRole("link", { name: "Skip to content" }));
    const main = screen.getByRole("main");
    expect(main).toHaveFocus();
    expect(scrolled.mock.contexts).toEqual([main]);
    expect([window.location.href, window.history.length]).toEqual(before);
    scrolled.mockRestore();
  });
});
