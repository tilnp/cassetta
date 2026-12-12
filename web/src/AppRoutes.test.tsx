import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { useSession } from "./test/handlers";
import { renderAt } from "./test/render";

describe("routes", () => {
  beforeEach(() => {
    useSession("admin");
  });

  it.each([
    ["/", "Overview"],
    ["/login", "Sign in"],
    ["/setup", "Set up Cassetta"],
    ["/import", "Import a ListenBrainz export"],
    ["/settings", "Settings"],
  ])("%s renders its page", async (path, heading) => {
    renderAt(path);
    expect(await screen.findByRole("heading", { level: 1, name: heading })).toBeInTheDocument();
  });

  it("renders the not-found page for an unknown route, with a link home", async () => {
    renderAt("/no/such/page");
    expect(screen.getByRole("heading", { level: 1, name: "Page not found" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("link", { name: "Go to the overview" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });
});
