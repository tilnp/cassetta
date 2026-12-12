import { screen, within } from "@testing-library/react";
import { http } from "msw";

import { problem, useSession, useSettings, useSetup, useSyncs } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

describe("SettingsPage", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSyncs();
  });

  it("shows the page's skeleton while the settings load", async () => {
    server.use(http.get("/api/settings", () => new Promise<never>(() => undefined)));
    renderAt("/settings");
    expect(await screen.findByText("Loading the settings")).toHaveAttribute("role", "status");
    expect(screen.getByRole("region", { name: "ListenBrainz account" })).toBeInTheDocument();
  });

  it("shows the ListenBrainz username, read-only", async () => {
    useSettings({ lbUsername: "some_listener" });
    renderAt("/settings");
    await screen.findByText("some_listener");
    const account = screen.getByRole("region", { name: "ListenBrainz account" });
    expect(within(account).getByText("some_listener")).toBeInTheDocument();
    expect(within(account).queryByRole("textbox")).toBeNull();
  });

  it("shows an error with the request id and a retry", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    renderAt("/settings");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("asks to sign in again when the session has ended (401)", async () => {
    server.use(http.get("/api/settings", () => problem(401)));
    renderAt("/settings");
    expect(await screen.findByRole("alert")).toHaveTextContent("Sign in to see this page");
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/login?next=%2Fsettings",
    );
  });
});
