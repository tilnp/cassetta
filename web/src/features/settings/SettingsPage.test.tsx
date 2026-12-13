import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, useSession, useSettings, useSetup, useSyncs } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { SCHEME_KEY } from "../../theme";

const adminSections = [
  "ListenBrainz account",
  "Timezone",
  "Guest access",
  "Sync with ListenBrainz",
  "Data",
  "Account",
];

// The admin's sections render first as their skeleton, then loaded: wait for the loaded ones.
async function loaded() {
  await waitFor(() => {
    expect(screen.getByRole("region", { name: "Account" })).toBeInTheDocument();
    expect(screen.queryByText("Loading the settings")).toBeNull();
  });
}

afterEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute("data-scheme");
});

describe("SettingsPage for the admin", () => {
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

  it("shows Appearance and every admin section", async () => {
    useSettings();
    renderAt("/settings");
    await loaded();
    for (const name of ["Appearance", ...adminSections])
      expect(screen.getByRole("region", { name })).toBeInTheDocument();
  });

  it("indexes its sections, each link pointing at its section", async () => {
    useSettings();
    renderAt("/settings");
    await loaded();
    const index = screen.getByRole("navigation", { name: "Settings sections" });
    const links = within(index).getAllByRole("link");
    expect(links.map((a) => a.textContent)).toEqual([
      "Appearance",
      "ListenBrainz account",
      "Timezone",
      "Guest access",
      "Sync",
      "Data",
      "Account",
    ]);
    for (const link of links) {
      const id = link.getAttribute("href")?.replace(/^#/, "") ?? "";
      const target = document.getElementById(id);
      expect(target?.tagName, id).toBe("SECTION");
      expect(target).toHaveAccessibleName(
        link.textContent === "Sync" ? "Sync with ListenBrainz" : link.textContent,
      );
    }
  });

  it("shows the ListenBrainz username, read-only", async () => {
    useSettings({ lbUsername: "some_listener" });
    renderAt("/settings");
    await screen.findByText("some_listener");
    const account = screen.getByRole("region", { name: "ListenBrainz account" });
    expect(within(account).getByText("some_listener")).toBeInTheDocument();
    expect(within(account).queryByRole("textbox")).toBeNull();
  });

  it("holds the import in Data, no page of its own", async () => {
    useSettings();
    renderAt("/settings");
    await loaded();
    const data = screen.getByRole("region", { name: "Data" });
    expect(within(data).getByLabelText("ListenBrainz export (.zip)")).toBeInTheDocument();
    expect(within(data).queryByRole("link", { name: /import/i })).toBeNull();
  });

  it("shows an error with the request id and a retry", async () => {
    server.use(http.get("/api/settings", () => problem(500)));
    renderAt("/settings");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-500");
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("turns into the guest's page when the session has ended (401)", async () => {
    server.use(http.get("/api/settings", () => problem(401)));
    renderAt("/settings");
    await waitFor(() => {
      expect(screen.getByRole("link", { name: "Sign in" })).toBeInTheDocument();
    });
    expect(screen.queryByRole("region", { name: "ListenBrainz account" })).toBeNull();
  });

  it("signs the admin out from Account and shows the guest's page", async () => {
    useSettings();
    let deleted = false;
    server.use(
      http.delete("/api/session", ({ request }) => {
        deleted = request.headers.get("X-Cassetta-CSRF") === "1";
        useSession("guest");
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderAt("/settings");
    await loaded();
    const account = screen.getByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeInTheDocument();
    expect(deleted).toBe(true);
    for (const name of adminSections) expect(screen.queryByRole("region", { name })).toBeNull();
  });

  it("says when signing out failed, and stays signed in (review finding 3)", async () => {
    useSettings();
    server.use(http.delete("/api/session", () => problem(500)));
    renderAt("/settings");
    await loaded();
    const account = screen.getByRole("region", { name: "Account" });
    await userEvent.click(within(account).getByRole("button", { name: "Sign out" }));
    expect(await within(account).findByRole("alert")).toHaveTextContent(
      "Couldn't sign out: something went wrong (request id req-500).",
    );
    expect(within(account).getByRole("button", { name: "Sign out" })).toBeEnabled();
  });
});

describe("SettingsPage for a guest", () => {
  let settingsAsked = false;
  beforeEach(() => {
    settingsAsked = false;
    useSession("guest");
    useSetup(true);
    server.use(
      http.get("/api/settings", () => {
        settingsAsked = true;
        return problem(401);
      }),
    );
  });

  // A session that ends while an import is followed (/settings?job=42#data) comes back to it after signing in (code
  // review of PR #11).
  it("signs in back to the same address, its job and section kept", async () => {
    renderAt("/settings?job=42#data");
    expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/login?next=%2Fsettings%3Fjob%3D42%23data",
    );
  });

  it("shows Appearance and a way to sign in, and nothing of the admin's", async () => {
    renderAt("/settings");
    expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/login?next=%2Fsettings",
    );
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Appearance" })).toBeInTheDocument();
    for (const name of adminSections) expect(screen.queryByRole("region", { name })).toBeNull();
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Settings sections" })).toBeNull();
    expect(settingsAsked).toBe(false);
  });

  it("follows the system until a scheme is chosen, then keeps the choice", async () => {
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    expect(within(theme).getByRole("radio", { name: "System" })).toBeChecked();

    await userEvent.click(within(theme).getByRole("radio", { name: "Dark" }));
    expect(document.documentElement).toHaveAttribute("data-scheme", "dark");
    expect(localStorage.getItem(SCHEME_KEY)).toBe("dark");

    await userEvent.click(within(theme).getByRole("radio", { name: "System" }));
    expect(document.documentElement).not.toHaveAttribute("data-scheme");
    expect(localStorage.getItem(SCHEME_KEY)).toBeNull();
  });

  it("shows the stored choice", async () => {
    localStorage.setItem(SCHEME_KEY, "light");
    renderAt("/settings");
    const theme = await screen.findByRole("radiogroup", { name: "Theme" });
    await waitFor(() => {
      expect(within(theme).getByRole("radio", { name: "Light" })).toBeChecked();
    });
  });
});
