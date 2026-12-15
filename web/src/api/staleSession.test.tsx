import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";

import { problem, useSession, useSetup, useSyncs } from "../test/handlers";
import { renderAt } from "../test/render";
import { viewerKey } from "./viewer";
import { server } from "../test/server";

// Review finding 1: a session that ended on the server (idle timeout, a password change, another tab's sign-out)
// must not leave the app believing it is the admin.
describe("a session that has ended on the server", () => {
  it("turns the app into the guest view on a 401, so the admin can sign in again", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(http.get("/api/settings", () => problem(401)));
    renderAt("/settings/account");
    // The Settings › Sign in tab, which comes back to the page (docs/design.md, Settings).
    const tab = await screen.findByRole("region", { name: "Sign in" });
    expect(within(tab).getByLabelText("Password")).toBeInTheDocument();
    expect(
      within(screen.getByRole("navigation", { name: "Settings sections" })).getByRole("link", {
        name: "Sign in",
      }),
    ).toHaveAttribute("aria-current", "page");
    expect(screen.queryByRole("region", { name: "ListenBrainz account" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
  });

  it("drops the admin's cached answers with the role, the viewer's kinds among them", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(http.get("/api/settings", () => problem(401)));
    const { client } = renderAt("/settings/timezone");
    client.setQueryData(viewerKey, { timeframes: ["day"], heatmap: true });
    client.setQueryData(["stats", "artists", { timeframe: "all-time" }, 10, 0], {
      total: 1,
      rows: [],
    });
    await screen.findByRole("region", { name: "Sign in" });
    expect(client.getQueryData(viewerKey)).toBeUndefined();
    expect(
      client.getQueryData(["stats", "artists", { timeframe: "all-time" }, 10, 0]),
    ).toBeUndefined();
  });

  it("does the same on a mutation's 401", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(
      http.get("/api/settings", () => new Promise<never>(() => undefined)),
      http.delete("/api/session", () => problem(401)),
    );
    renderAt("/settings/account");
    const account = await screen.findByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeInTheDocument();
  });
});
