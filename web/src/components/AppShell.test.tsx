import { render, screen } from "@testing-library/react";

import { AppShell } from "./AppShell";

describe("AppShell", () => {
  it("renders the banner, navigation, main and footer landmarks", () => {
    render(
      <AppShell nav={<a href="/settings">Settings</a>} version="1.2.3">
        <h1>Page</h1>
      </AppShell>,
    );
    expect(screen.getByRole("banner")).toHaveTextContent("Cassetta");
    expect(screen.getByRole("navigation", { name: "Main" })).toContainElement(
      screen.getByRole("link", { name: "Settings" }),
    );
    expect(screen.getByRole("main")).toContainElement(
      screen.getByRole("heading", { name: "Page" }),
    );
    expect(screen.getByRole("contentinfo")).toHaveTextContent("1.2.3");
  });

  it("starts with a skip link to the main content", () => {
    render(<AppShell nav={null} version="dev" />);
    const skip = screen.getByRole("link", { name: "Skip to content" });
    expect(skip).toHaveAttribute("href", "#main");
    expect(screen.getByRole("main")).toHaveAttribute("id", "main");
    expect(document.body.querySelector("a")).toBe(skip);
  });
});
