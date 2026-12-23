import type { QueryClient } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";

import { problem, useSession, useSettings, useSetup, useSyncs } from "../test/handlers";
import { renderAt } from "../test/render";
import { sessionKey } from "./session";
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

// The session is asked for again in the background: a check that fails says nothing about the session, so it must not
// replace the page, nor what was typed into it.
describe("a session check that fails", () => {
  const failCheck = async (client: QueryClient) => {
    server.use(http.get("/api/session", () => problem(500)));
    await act(async () => {
      await client.refetchQueries({ queryKey: sessionKey });
      await new Promise((r) => setTimeout(r, 0)); // the query cache tells the page in a timer
    });
    expect(client.getQueryState(sessionKey)?.status).toBe("error");
  };

  it("keeps an admin page and what was typed", async () => {
    useSession("admin");
    useSetup(false);
    const { client } = renderAt("/setup");
    await userEvent.type(await screen.findByLabelText("ListenBrainz username"), "listener");
    await failCheck(client);
    expect(screen.getByLabelText("ListenBrainz username")).toHaveValue("listener");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps a settings page and an unsaved choice", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    const { client } = renderAt("/settings/guest-access");
    const heatmap = () => screen.getByRole("checkbox", { name: "Activity heatmap" });
    await waitFor(() => {
      expect(heatmap()).toBeEnabled(); // the skeleton's is disabled
    });
    await userEvent.click(heatmap());
    expect(heatmap()).not.toBeChecked();
    await failCheck(client);
    expect(heatmap()).not.toBeChecked();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each(["/setup", "/settings/account"])(
    "is an error at %s when it is the first",
    async (path) => {
      server.use(http.get("/api/session", () => problem(500)));
      renderAt(path);
      expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
    },
  );
});
