import { screen } from "@testing-library/react";

import { renderAt } from "../../test/render";

const SECRET = "the title of a hidden track";

function Broken(): never {
  throw new Error(SECRET);
}

// React Router's own page would show the error and its code (ADR-0005).
describe("a page that crashes", () => {
  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => undefined); // React tells the console
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each(["admin", "guest"] as const)("says so to the %s, without any detail", (role) => {
    renderAt("/rewind/2025", <Broken />, role);
    expect(screen.getByRole("heading", { level: 1, name: "Something went wrong" })).toBeVisible();
    expect(document.title).toBe("Something went wrong · Cassetta");
    expect(screen.getByRole("button", { name: "Reload the page" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Go to the overview" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("main")).toBeVisible();
    expect(document.body.textContent).not.toMatch(/hidden|Error|at |developer/);
  });
});
