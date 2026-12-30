import { screen, within } from "@testing-library/react";
import { http } from "msw";

import {
  useRewindPeriods,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
  useTotals,
  useViewer,
} from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";

// docs/design.md: the navigation holds Home, Settings and About for everyone and Rewind for who may open it; signing in and out and
// the import live in Settings.
describe("the main navigation", () => {
  beforeEach(() => {
    useSetup(true);
    useTotals();
    useSettings();
    useSyncs();
  });

  it.each(["guest", "admin"] as const)(
    "shows the %s Home, Settings and About, nothing else, without Rewind",
    async (role) => {
      useSession(role);
      useViewer({ rewind: [] });
      renderAt("/");
      const nav = screen.getByRole("navigation", { name: "Main" });
      expect(await within(nav).findByRole("link", { name: "Settings" })).toHaveAttribute(
        "href",
        "/settings",
      );
      expect(within(nav).getByRole("link", { name: "Home" })).toHaveAttribute("href", "/");
      expect(within(nav).getByRole("link", { name: "About" })).toHaveAttribute("href", "/about");
      expect(within(nav).getAllByRole("link")).toHaveLength(3);
      expect(within(nav).queryByRole("button")).toBeNull();
    },
  );

  // About comes after Settings: below it on the rail, right of it on phones. At most five items (docs/design.md, Rules).
  it.each(["guest", "admin"] as const)("shows the %s all four in their order", async (role) => {
    useSession(role);
    useViewer({ rewind: [{ kind: "week", from: "2026-W40" }] });
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: "Rewind" })).toHaveAttribute(
      "href",
      "/rewind",
    );
    expect(
      within(nav)
        .getAllByRole("link")
        .map((a) => a.textContent),
    ).toEqual(["Home", "Rewind", "Settings", "About"]);
  });

  it("gives every item its icon beside its name", async () => {
    useSession("guest");
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    await within(nav).findByRole("link", { name: "Rewind" });
    for (const link of within(nav).getAllByRole("link"))
      expect(link.querySelector("svg[aria-hidden='true']")).not.toBeNull();
  });

  it.each([
    ["/", "Home"],
    ["/rewind", "Rewind"],
    ["/rewind/2025-03", "Rewind"],
    ["/settings", "Settings"],
    ["/settings/sync", "Settings"],
    ["/import", "Settings"],
    ["/about", "About"],
    ["/about/", "About"],
    ["/settings/info", "About"],
  ])("marks the current item on %s", async (path, current) => {
    useSession("admin");
    useRewindPeriods();
    server.use(http.get("/api/imports/:id", () => new Promise<never>(() => undefined)));
    renderAt(path);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: current })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(nav.querySelectorAll("[aria-current]")).toHaveLength(1);
  });
});
