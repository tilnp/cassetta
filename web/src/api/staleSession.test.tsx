import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";

import { problem, useSession, useSetup, useSyncs } from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";

// Review finding 1: a session that ended on the server (idle timeout, a password change, another tab's sign-out)
// must not leave the app believing it is the admin.
describe("a session that has ended on the server", () => {
  it("turns the app into the guest view on a 401, so the admin can sign in again", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(http.get("/api/settings", () => problem(401)));
    renderAt("/settings");
    expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(within(nav).getByRole("link", { name: "Sign in" })).toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Settings" })).toBeNull();
    expect(screen.getByLabelText("Password")).toBeInTheDocument();
  });

  it("does the same on a mutation's 401", async () => {
    useSession("admin");
    useSetup(true);
    useSyncs();
    server.use(
      http.get("/api/settings", () => new Promise<never>(() => undefined)),
      http.delete("/api/session", () => problem(401)),
    );
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    await userEvent.click(await within(nav).findByRole("button", { name: "Sign out" }));
    expect(await within(nav).findByRole("link", { name: "Sign in" })).toBeInTheDocument();
  });
});
