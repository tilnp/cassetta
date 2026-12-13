import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, useSession, useSetup, useTotals } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

async function signIn(password = "correct horse battery staple") {
  await userEvent.type(await screen.findByLabelText("Password"), password);
  await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
}

describe("LoginPage", () => {
  beforeEach(() => {
    useSession("guest");
    useSetup(true);
  });

  it("signs in and goes to the page that asked for it", async () => {
    let body: unknown;
    server.use(
      http.post("/api/session", async ({ request }) => {
        body = await request.json();
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
      http.get("/api/settings", () => new Promise<never>(() => undefined)),
    );
    renderAt("/login?next=%2Fsettings");
    await signIn();
    expect(await screen.findByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    expect(body).toEqual({ password: "correct horse battery staple" });
  });

  it("says a wrong password is wrong", async () => {
    server.use(http.post("/api/session", () => problem(401)));
    renderAt("/login");
    await signIn("nope");
    expect(await screen.findByRole("alert")).toHaveTextContent("Wrong password.");
    expect(screen.getByLabelText("Password")).toHaveValue("");
  });

  it("says when to try again after too many attempts", async () => {
    server.use(http.post("/api/session", () => problem(429, { "Retry-After": "12" })));
    renderAt("/login");
    await signIn();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many sign-in attempts. Try again in 12 seconds.",
    );
  });

  it("says sign-in is busy on a 503", async () => {
    server.use(http.post("/api/session", () => problem(503)));
    renderAt("/login");
    await signIn();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many sign-ins are being checked. Try again in a moment.",
    );
  });

  it("shows the request id of another failure", async () => {
    server.use(http.post("/api/session", () => problem(500)));
    renderAt("/login");
    await signIn();
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
  });

  it("sends a signed-in admin home", async () => {
    useSession("admin");
    renderAt("/login");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });
});

describe("navigation and sign-out", () => {
  it("shows a guest the overview and a sign-in link only", async () => {
    useSession("guest");
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: "Sign in" })).toBeInTheDocument();
    expect(within(nav).getByRole("link", { name: "Overview" })).toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Settings" })).toBeNull();
    expect(within(nav).queryByRole("link", { name: "Import" })).toBeNull();
  });

  it("signs the admin out and shows the guest view", async () => {
    useSession("admin");
    useSetup(true);
    let deleted = false;
    server.use(
      http.delete("/api/session", ({ request }) => {
        deleted = request.headers.get("X-Cassetta-CSRF") === "1";
        useSession("guest");
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(await within(nav).findByRole("link", { name: "Settings" })).toBeInTheDocument();
    await userEvent.click(within(nav).getByRole("button", { name: "Sign out" }));
    expect(await within(nav).findByRole("link", { name: "Sign in" })).toBeInTheDocument();
    expect(deleted).toBe(true);
    expect(within(nav).queryByRole("link", { name: "Settings" })).toBeNull();
  });

  it("says when signing out failed, and stays signed in (review finding 3)", async () => {
    useSession("admin");
    useSetup(true);
    useTotals();
    server.use(http.delete("/api/session", () => problem(500)));
    renderAt("/");
    const nav = screen.getByRole("navigation", { name: "Main" });
    await userEvent.click(await within(nav).findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't sign out: something went wrong (request id req-500).",
    );
    expect(within(nav).getByRole("button", { name: "Sign out" })).toBeEnabled();
  });

  it.each(["/settings", "/import", "/setup"])("sends a guest at %s to sign in", async (path) => {
    useSession("guest");
    renderAt(path);
    expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByLabelText("Password")).toBeInTheDocument();
    });
  });
});
