import { screen, within } from "@testing-library/react";
import { http } from "msw";

import { useSession, useSettings, useSetup, useSyncs, useTotals } from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";

// docs/design.md: the navigation holds Home and Settings for everyone in iteration 1; signing in and out and the
// import live in Settings.
describe("the main navigation", () => {
  beforeEach(() => {
    useSetup(true);
    useTotals();
    useSettings();
    useSyncs();
  });

  it.each(["guest", "admin"] as const)(
    "shows the %s Home and Settings, nothing else",
    async (role) => {
      useSession(role);
      renderAt("/");
      const nav = screen.getByRole("navigation", { name: "Main" });
      expect(await within(nav).findByRole("link", { name: "Settings" })).toHaveAttribute(
        "href",
        "/settings",
      );
      expect(within(nav).getByRole("link", { name: "Home" })).toHaveAttribute("href", "/");
      expect(within(nav).getAllByRole("link")).toHaveLength(2);
      expect(within(nav).queryByRole("button")).toBeNull();
    },
  );

  it("gives every item its icon beside its name", async () => {
    useSession("guest");
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    await within(nav).findByRole("link", { name: "Settings" });
    for (const link of within(nav).getAllByRole("link"))
      expect(link.querySelector("svg[aria-hidden='true']")).not.toBeNull();
  });

  it.each([
    ["/", "Home"],
    ["/settings", "Settings"],
    ["/settings/sync", "Settings"],
    ["/import", "Settings"],
  ])("marks the current item on %s", async (path, current) => {
    useSession("admin");
    server.use(http.get("/api/imports/:id", () => new Promise<never>(() => undefined)));
    renderAt(path);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: current })).toHaveAttribute(
      "aria-current",
      "page",
    );
    const other = current === "Home" ? "Settings" : "Home";
    expect(within(nav).getByRole("link", { name: other })).not.toHaveAttribute("aria-current");
  });
});
