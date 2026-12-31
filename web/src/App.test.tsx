import { render, screen } from "@testing-library/react";
import { createBrowserRouter } from "react-router";

import { App } from "./App";
import { routes } from "./routes";
import { useSession } from "./test/handlers";

describe("App", () => {
  it("renders the page at the browser's address inside the shell", () => {
    useSession("guest");
    window.history.replaceState(null, "", "/no/such/page");
    const router = createBrowserRouter(routes());
    render(<App router={router} />);
    expect(screen.getByRole("banner")).toHaveTextContent("Cassetta");
    expect(screen.getByRole("heading", { level: 1, name: "Page not found" })).toBeInTheDocument();
    expect(document.title).toBe("Page not found · Cassetta");
    router.dispose();
  });
});
