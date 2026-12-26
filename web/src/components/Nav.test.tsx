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

// docs/design.md: the navigation holds Home and Settings for everyone and Rewind for who may open it; signing in and out and
// the import live in Settings.
describe("the main navigation", () => {
  beforeEach(() => {
    useSetup(true);
    useTotals();
    useSettings();
    useSyncs();
  });

  it.each(["guest", "admin"] as const)(
    "shows the %s Home and Settings, nothing else, without Rewind",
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
      expect(within(nav).getAllByRole("link")).toHaveLength(2);
      expect(within(nav).queryByRole("button")).toBeNull();
    },
  );

  it("shows Rewind between Home and Settings to who may open a kind of it", async () => {
    useSession("guest");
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
    ).toEqual(["Home", "Rewind", "Settings"]);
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
    const other = current === "Home" ? "Settings" : "Home";
    expect(within(nav).getByRole("link", { name: other })).not.toHaveAttribute("aria-current");
  });
});
