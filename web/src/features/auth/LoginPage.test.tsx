import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { sessionKey } from "../../api/session";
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

  it("goes to the page that asked for it when another tab signs in", async () => {
    server.use(http.get("/api/settings", () => new Promise<never>(() => undefined)));
    const { client } = renderAt("/login?next=%2Fsettings");
    await screen.findByLabelText("Password");
    client.setQueryData(sessionKey, { role: "admin" });
    expect(await screen.findByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
  });

  it("goes home when next is the sign-in page itself", async () => {
    useTotals();
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    renderAt("/login?next=%2Flogin");
    await signIn();
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });

  // First-run setup comes first: Settings stays open before setup (so the admin can sign out), but signing in still
  // leads to setup while it isn't done, whatever page asked for it.
  it("goes to setup instead while setup isn't done", async () => {
    useSetup(false);
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    renderAt("/login?next=%2Fsettings");
    await signIn();
    expect(
      await screen.findByRole("heading", { level: 1, name: "Set up Cassetta" }),
    ).toBeInTheDocument();
  });

  it("says a wrong password is wrong", async () => {
    server.use(http.post("/api/session", () => problem(401)));
    renderAt("/login");
    await signIn("nope");
    expect(await screen.findByRole("alert")).toHaveTextContent("Wrong password.");
    expect(screen.getByLabelText("Password")).toHaveValue("");
  });

  it("links the error to the password, marked invalid only when it was wrong", async () => {
    server.use(http.post("/api/session", () => problem(401)));
    renderAt("/login");
    expect(await screen.findByLabelText("Password")).not.toHaveAccessibleDescription();
    await signIn("nope");
    await screen.findByRole("alert");
    expect(screen.getByLabelText("Password")).toBeInvalid();
    expect(screen.getByLabelText("Password")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription("Wrong password.");
    server.use(http.post("/api/session", () => problem(503)));
    await signIn("right");
    await waitFor(() => {
      expect(screen.getByLabelText("Password")).toHaveAccessibleDescription(
        "Cassetta is busy. Try again in a moment.",
      );
    });
    expect(screen.getByLabelText("Password")).not.toHaveAttribute("aria-invalid");
  });

  it("says when to try again after too many attempts", async () => {
    server.use(http.post("/api/session", () => problem(429, { "Retry-After": "12" })));
    renderAt("/login");
    await signIn();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many sign-in attempts. Try again in 12 seconds.",
    );
  });

  // Too many sign-ins at once, a database that stays busy or a server that stops: the 503 doesn't say which.
  it("says Cassetta is busy on a 503", async () => {
    server.use(http.post("/api/session", () => problem(503)));
    renderAt("/login");
    await signIn();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Cassetta is busy. Try again in a moment.",
    );
  });

  it("shows another failure without its request id: the visitor is a guest", async () => {
    server.use(http.post("/api/session", () => problem(500)));
    renderAt("/login");
    await signIn();
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Something went wrong.");
    expect(alert).not.toHaveTextContent("req-500");
  });

  it("sends a signed-in admin home", async () => {
    useSession("admin");
    renderAt("/login");
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
  });
});

// Signing out and the navigation are tested with the settings page and the navigation.
describe("admin pages", () => {
  it.each(["/import", "/setup"])("sends a guest at %s to sign in", async (path) => {
    useSession("guest");
    renderAt(path);
    expect(await screen.findByRole("heading", { level: 1, name: "Sign in" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByLabelText("Password")).toBeInTheDocument();
    });
  });
});
