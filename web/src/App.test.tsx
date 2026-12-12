import { render, screen } from "@testing-library/react";

import { App } from "./App";
import { useSession } from "./test/handlers";

describe("App", () => {
  it("renders the page at the browser's address inside the shell", () => {
    useSession("guest");
    window.history.replaceState(null, "", "/no/such/page");
    render(<App />);
    expect(screen.getByRole("banner")).toHaveTextContent("Cassetta");
    expect(screen.getByRole("heading", { level: 1, name: "Page not found" })).toBeInTheDocument();
    expect(document.title).toBe("Page not found · Cassetta");
  });
});
